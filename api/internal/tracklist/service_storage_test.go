package tracklist

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
)

type garageStorageStub struct {
	putKey       string
	presignedKey string
	presignedURL string
}

func (s *garageStorageStub) PutObject(_ context.Context, _, key string, _ io.Reader, _ int64, _ minio.PutObjectOptions) (minio.UploadInfo, error) {
	s.putKey = key
	return minio.UploadInfo{}, nil
}

func (s *garageStorageStub) PresignedGetObject(_ context.Context, _, key string, _ time.Duration, _ map[string]string) (string, error) {
	s.presignedKey = key
	return s.presignedURL, nil
}

type artworkRepoStub struct {
	savedTrackID uuid.UUID
	savedURL     string
}

func (r *artworkRepoStub) Create(context.Context, *Tracklist, []Track) error { return nil }
func (r *artworkRepoStub) Get(context.Context, uuid.UUID) (*Tracklist, []Track, error) {
	return nil, nil, nil
}
func (r *artworkRepoStub) List(context.Context) ([]Tracklist, error) { return nil, nil }
func (r *artworkRepoStub) UpdateTrack(context.Context, uuid.UUID, uuid.UUID, UpdateTrackRequest) error {
	return nil
}
func (r *artworkRepoStub) UpdateTitle(context.Context, uuid.UUID, string) error { return nil }

func (r *artworkRepoStub) LinkedGigs(context.Context, uuid.UUID) ([]LinkedGig, error) {
	return nil, nil
}

func (r *artworkRepoStub) AddTrack(context.Context, uuid.UUID, CreateTrackRequest) (*Track, error) {
	return nil, nil
}

func (r *artworkRepoStub) ReorderTracks(context.Context, uuid.UUID, []uuid.UUID) error { return nil }

func (r *artworkRepoStub) SoftDelete(context.Context, uuid.UUID) error { return nil }
func (r *artworkRepoStub) UpdateArtworkStatus(context.Context, uuid.UUID, string, string, string) error {
	return nil
}
func (r *artworkRepoStub) SaveManualArtwork(_ context.Context, trackID uuid.UUID, artworkURL string) error {
	r.savedTrackID = trackID
	r.savedURL = artworkURL
	return nil
}

func TestSaveManualArtwork_UsesGaragePresignedURL(t *testing.T) {
	trackID := uuid.New()
	store := &garageStorageStub{presignedURL: "http://127.0.0.1:39000/klubhub/signed"}
	repo := &artworkRepoStub{}
	svc := NewService(repo, store, nil, ServiceConfig{StorageBucket: "klubhub"})

	if err := svc.SaveManualArtwork(context.Background(), uuid.New(), trackID, []byte("jpeg"), "image/jpeg"); err != nil {
		t.Fatalf("SaveManualArtwork: %v", err)
	}

	wantKey := "cover-art/manual/" + trackID.String() + ".jpg"
	if store.putKey != wantKey || store.presignedKey != wantKey {
		t.Fatalf("storage keys: put=%q presigned=%q, want %q", store.putKey, store.presignedKey, wantKey)
	}
	if repo.savedTrackID != trackID {
		t.Fatalf("saved track ID = %s, want %s", repo.savedTrackID, trackID)
	}
	if repo.savedURL != store.presignedURL {
		t.Fatalf("saved URL = %q, want Garage presigned URL %q", repo.savedURL, store.presignedURL)
	}
}

// signingStorageStub returns a new link that names the key it signed.
type signingStorageStub struct{ garageStorageStub }

func (s *signingStorageStub) PresignedGetObject(_ context.Context, bucket, key string, _ time.Duration, _ map[string]string) (string, error) {
	return "https://files.example/" + bucket + "/" + key + "?new", nil
}

func TestReadsRenewOnlyOurOwnCoverLinks(t *testing.T) {
	saved := []string{
		"https://old.example/klubhub/cover-art/manual/a.jpg?X-Amz-Expires=604800",
		"http://127.0.0.1:39000/klubhub/cover-art/0123456789abcdef.jpg?X-Amz-Expires=604800",
		"https://i.scdn.co/image/abc",
		"https://files.example/klubhub/raw-uploads/private.txt",
		"placeholder://default",
		"",
	}
	want := []string{
		"https://files.example/klubhub/cover-art/manual/a.jpg?new",
		"https://files.example/klubhub/cover-art/0123456789abcdef.jpg?new",
		saved[2], saved[3], saved[4], saved[5],
	}
	id := uuid.New()
	reads := map[string]func(*Service) ([]Track, error){
		"open": func(s *Service) ([]Track, error) {
			_, tracks, err := s.GetWithTracks(context.Background(), id)
			return tracks, err
		},
		"reorder": func(s *Service) ([]Track, error) { return s.ReorderTracks(context.Background(), id, nil) },
		"edit": func(s *Service) ([]Track, error) {
			var tracks []Track
			_, all, _ := s.repo.Get(context.Background(), id)
			for _, t := range all {
				got, err := s.UpdateTrack(context.Background(), id, t.ID, UpdateTrackRequest{})
				if err != nil {
					return nil, err
				}
				tracks = append(tracks, *got)
			}
			return tracks, nil
		},
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			repo := &uploadRepoStub{}
			for _, u := range saved {
				repo.getTracks = append(repo.getTracks, Track{ID: uuid.New(), ArtworkURL: u})
			}
			svc := NewService(repo, &signingStorageStub{}, nil, ServiceConfig{StorageBucket: "klubhub"})
			tracks, err := read(svc)
			if err != nil {
				t.Fatal(err)
			}
			for i := range want {
				if tracks[i].ArtworkURL != want[i] {
					t.Errorf("cover %d = %q, want %q", i, tracks[i].ArtworkURL, want[i])
				}
			}
		})
	}
}
