package tracklist

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
)

// Service provides business logic for tracklists
type Service struct {
	repo       tracklistRepoIface
	storage    storageIface
	artwork    artworkServiceIface
	config     ServiceConfig
	httpClient *http.Client
}

// serviceConfig holds configuration for the service
type ServiceConfig struct {
	NuxtInternalURL string
	StorageBucket   string
	MaxUploadBytes  int64
}

// tracklistRepoIface defines the interface for the tracklist repository
type tracklistRepoIface interface {
	Create(ctx context.Context, tl *Tracklist, tracks []Track) error
	Get(ctx context.Context, id uuid.UUID) (*Tracklist, []Track, error)
	List(ctx context.Context) ([]Tracklist, error)
	UpdateTrack(ctx context.Context, tracklistID, trackID uuid.UUID, req UpdateTrackRequest) error
	UpdateTitle(ctx context.Context, id uuid.UUID, title string) error
	LinkedGigs(ctx context.Context, id uuid.UUID) ([]LinkedGig, error)
	AddTrack(ctx context.Context, tracklistID uuid.UUID, req CreateTrackRequest) (*Track, error)
	ReorderTracks(ctx context.Context, tracklistID uuid.UUID, ids []uuid.UUID) error
	SoftDelete(ctx context.Context, id uuid.UUID) error
	UpdateArtworkStatus(ctx context.Context, trackID uuid.UUID, status, url, source string) error
	SaveManualArtwork(ctx context.Context, trackID uuid.UUID, artworkURL string) error
}

// artworkServiceIface defines the interface for the artwork service
type artworkServiceIface interface {
	FetchAll(ctx context.Context, tracks []Track)
}

// storageIface defines the interface for object storage
type storageIface interface {
	PutObject(ctx context.Context, bucketName, objectName string, reader io.Reader, size int64, opts minio.PutObjectOptions) (minio.UploadInfo, error)
	PresignedGetObject(ctx context.Context, bucketName, objectName string, expiry time.Duration, reqParams map[string]string) (string, error)
}

// artworkLinkExpiry is how long a cover link works; reads renew it.
const artworkLinkExpiry = 7 * 24 * time.Hour

// NewService creates a new Service with the given dependencies
func NewService(repo tracklistRepoIface, storage storageIface, artwork artworkServiceIface, config ServiceConfig) *Service {
	return &Service{
		repo:       repo,
		storage:    storage,
		artwork:    artwork,
		config:     config,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// Upload handles the upload of a tracklist file
func (s *Service) Upload(ctx context.Context, filename string, body []byte, size int64) (*Tracklist, []Track, []ParseWarning, error) {
	// Check file size
	if size > s.config.MaxUploadBytes {
		return nil, nil, nil, ErrFileTooLarge
	}

	// Parse the TSV file
	tracks, warnings, err := ParseRekordboxTSV(bytes.NewReader(body))
	if err != nil {
		return nil, nil, nil, err
	}

	// Generate tracklist ID
	tlID := uuid.New()

	// Create tracklist
	tl := Tracklist{
		ID:              tlID,
		Title:           filename,
		SourceFormat:    "rekordbox", // TODO: detect format properly
		RawFilePath:     "",          // Set after storing in Garage via S3
		Preset:          "default",
		VisibleFields:   `["title","artist","bpm","key","time_played"]`,
		BgMode:          "solid",
		BgValue:         "",
		MaxTracks:       30,
		TrackRangeStart: 0,
		TrackRangeEnd:   0,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
		DeletedAt:       nil,
	}

	// Store raw file in Garage via its S3-compatible API.
	if s.storage != nil && s.config.StorageBucket != "" {
		objectName := "raw-uploads/" + tlID.String() + "/" + filename
		opts := minio.PutObjectOptions{ContentType: "application/octet-stream"}
		reader := bytes.NewReader(body)
		_, err := s.storage.PutObject(ctx, s.config.StorageBucket, objectName, reader, size, opts)
		if err != nil {
			return nil, nil, nil, err
		}
		tl.RawFilePath = objectName
	}

	// The parser knows nothing about persistence: give every track its own
	// ID and point it at this tracklist, otherwise the insert violates
	// tracks_tracklist_id_fkey with the zero UUID.
	for i := range tracks {
		if tracks[i].ID == uuid.Nil {
			tracks[i].ID = uuid.New()
		}
		tracks[i].TracklistID = tlID
	}

	// Save to database
	if err := s.repo.Create(ctx, &tl, tracks); err != nil {
		return nil, nil, nil, err
	}

	// Start artwork fetching as a fire-and-forget goroutine
	if s.artwork != nil {
		go func() {
			// Use background context to avoid cancellation from the request context
			s.artwork.FetchAll(context.Background(), tracks)
		}()
	}

	return &tl, tracks, warnings, nil
}

// GetWithTracks returns a tracklist with its tracks
func (s *Service) GetWithTracks(ctx context.Context, id uuid.UUID) (*Tracklist, []Track, error) {
	tl, tracks, err := s.repo.Get(ctx, id)
	s.signArtwork(ctx, tracks)
	return tl, tracks, err
}

// signArtwork renews the link of every cover kept in our own storage. The
// saved link expires after artworkLinkExpiry; links to other sites stay as
// they are.
func (s *Service) signArtwork(ctx context.Context, tracks []Track) {
	if s.storage == nil || s.config.StorageBucket == "" {
		return
	}
	for i := range tracks {
		u, err := url.Parse(tracks[i].ArtworkURL)
		if err != nil {
			continue
		}
		key, ours := strings.CutPrefix(u.Path, "/"+s.config.StorageBucket+"/")
		if !ours || !strings.HasPrefix(key, "cover-art/") {
			continue
		}
		if signed, err := s.storage.PresignedGetObject(ctx, s.config.StorageBucket, key, artworkLinkExpiry, nil); err == nil {
			tracks[i].ArtworkURL = signed
		}
	}
}

// List returns all tracklists
func (s *Service) List(ctx context.Context) ([]Tracklist, error) {
	return s.repo.List(ctx)
}

// UpdateTitle renames a tracklist and returns it. The title is trimmed;
// ErrInvalidTitle if it is empty, over MaxTitleChars or contains NUL.
func (s *Service) UpdateTitle(ctx context.Context, id uuid.UUID, title string) (*Tracklist, error) {
	title, err := NormalizeTitle(title)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateTitle(ctx, id, title); err != nil {
		return nil, err
	}
	tl, _, err := s.repo.Get(ctx, id)
	return tl, err
}

// LinkedGigs returns the gigs this tracklist is linked to.
func (s *Service) LinkedGigs(ctx context.Context, id uuid.UUID) ([]LinkedGig, error) {
	return s.repo.LinkedGigs(ctx, id)
}

// AddTrack adds a manually entered track at the end of a tracklist.
// ErrInvalidTrack for a blank or over-long title, an unknown media or a bad BPM.
func (s *Service) AddTrack(ctx context.Context, tracklistID uuid.UUID, req CreateTrackRequest) (*Track, error) {
	req, err := req.Normalize()
	if err != nil {
		return nil, err
	}
	return s.repo.AddTrack(ctx, tracklistID, req)
}

// ReorderTracks sets the track order and returns the tracks in that order.
// ids must be every live track of the tracklist exactly once (ErrInvalidTrack).
func (s *Service) ReorderTracks(ctx context.Context, tracklistID uuid.UUID, ids []uuid.UUID) ([]Track, error) {
	if err := s.repo.ReorderTracks(ctx, tracklistID, ids); err != nil {
		return nil, err
	}
	_, tracks, err := s.GetWithTracks(ctx, tracklistID)
	return tracks, err
}

// UpdateTrack updates a track
func (s *Service) UpdateTrack(ctx context.Context, tracklistID, trackID uuid.UUID, req UpdateTrackRequest) (*Track, error) {
	if req.Media != nil && !ValidMedia(*req.Media) {
		return nil, ErrInvalidTrack
	}
	err := s.repo.UpdateTrack(ctx, tracklistID, trackID, req)
	if err != nil {
		return nil, err
	}
	// Get the updated track
	_, tracks, err := s.GetWithTracks(ctx, tracklistID)
	if err != nil {
		return nil, err
	}
	for _, t := range tracks {
		if t.ID == trackID {
			return &t, nil
		}
	}
	return nil, ErrNotFound
}

// SoftDelete soft-deletes a tracklist
func (s *Service) SoftDelete(ctx context.Context, id uuid.UUID) error {
	return s.repo.SoftDelete(ctx, id)
}

// SaveManualArtwork saves manual artwork for a track
func (s *Service) SaveManualArtwork(ctx context.Context, tracklistID, trackID uuid.UUID, imageData []byte, contentType string) error {
	// Store image in Garage via its S3-compatible API.
	if s.storage != nil && s.config.StorageBucket != "" {
		objectName := "cover-art/manual/" + trackID.String() + ".jpg"
		opts := minio.PutObjectOptions{ContentType: contentType}
		reader := bytes.NewReader(imageData)
		_, err := s.storage.PutObject(ctx, s.config.StorageBucket, objectName, reader, int64(len(imageData)), opts)
		if err != nil {
			return err
		}

		// Use the configured Garage public endpoint via S3 signing. Never
		// hard-code the legacy MinIO port; it breaks Garage deployments.
		artworkURL, err := s.storage.PresignedGetObject(
			ctx, s.config.StorageBucket, objectName, artworkLinkExpiry, nil,
		)
		if err != nil {
			return fmt.Errorf("presign manual artwork: %w", err)
		}

		// Save to database
		return s.repo.SaveManualArtwork(ctx, trackID, artworkURL)
	}

	// If no storage is configured, just save to database with a placeholder URL
	return s.repo.SaveManualArtwork(ctx, trackID, "placeholder://manual/"+trackID.String())
}

// GenerateImage calls the Nuxt screenshot endpoint for the given format ("story", "square", "both"),
// stores the PNG(s) in Garage via S3, and returns presigned URL(s).
// format must be "story", "square", or "both".
func (s *Service) GenerateImage(ctx context.Context, id uuid.UUID, format string) (map[string]string, error) {
	validFormats := map[string]bool{"story": true, "square": true, "both": true}
	if !validFormats[format] {
		return nil, fmt.Errorf("invalid format: %s", format)
	}

	formats := []string{format}
	if format == "both" {
		formats = []string{"story", "square"}
	}

	result := make(map[string]string, len(formats))
	for _, f := range formats {
		url := fmt.Sprintf("%s/api/screenshot/tracklist/%s?format=%s",
			s.config.NuxtInternalURL, id, f)

		resp, err := s.httpClient.Get(url)
		if err != nil {
			return nil, fmt.Errorf("screenshot request for %s: %w", f, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("screenshot returned %d for format %s", resp.StatusCode, f)
		}

		objectKey := fmt.Sprintf("tracklist-images/%s/%s.png", id, f)
		_, err = s.storage.PutObject(ctx, s.config.StorageBucket, objectKey,
			resp.Body, resp.ContentLength,
			minio.PutObjectOptions{ContentType: "image/png"})
		if err != nil {
			return nil, fmt.Errorf("object storage write %s: %w", f, err)
		}

		presigned, err := s.storage.PresignedGetObject(ctx, s.config.StorageBucket, objectKey,
			7*24*time.Hour, nil)
		if err != nil {
			return nil, fmt.Errorf("presign %s: %w", f, err)
		}
		result[f] = presigned
	}
	return result, nil
}
