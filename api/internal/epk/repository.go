package epk

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("not found")

// repoIface defines the DB operations for the EPK package.
type repoIface interface {
	GetContent(ctx context.Context) (*EPKContent, error)
	UpsertContent(ctx context.Context, req UpsertEPKContentRequest) (*EPKContent, error)
	// InsertExport persists an export row. garageObjectKey is the
	// canonical Garage (S3-compatible) object key for the exported PDF.
	InsertExport(ctx context.Context, garageObjectKey string) (*EPKExport, error)
	ListExports(ctx context.Context) ([]EPKExport, error)
	DeleteExport(ctx context.Context, id uuid.UUID) error
}

// Repository provides DB access for the EPK package.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository creates a Repository backed by the given pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// GetContent returns the singleton epk_content row, or nil if none exists yet.
func (r *Repository) GetContent(ctx context.Context) (*EPKContent, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, bio_short, bio_long, tech_rider, stage_plot_path,
		       gig_highlights, press_quotes, photo_paths, section_visibility,
		       created_at, updated_at
		FROM epk_content
		LIMIT 1`)

	return scanContent(row)
}

// UpsertContent updates the singleton row, creating it first if needed. It must
// not name the unique index in ON CONFLICT, because that index will get a
// tenant and this version must keep working after a rollback (ADR 0008).
// Only non-nil fields in req are applied; JSONB slices/maps replace existing values when provided.
func (r *Repository) UpsertContent(ctx context.Context, req UpsertEPKContentRequest) (*EPKContent, error) {
	// Encode JSONB fields.
	gigHighlightsJSON, err := jsonMarshal(req.GigHighlights)
	if err != nil {
		return nil, err
	}
	pressQuotesJSON, err := jsonMarshal(req.PressQuotes)
	if err != nil {
		return nil, err
	}
	photoPathsJSON, err := jsonMarshal(req.PhotoPaths)
	if err != nil {
		return nil, err
	}
	sectionVisJSON, err := jsonMarshal(req.SectionVisibility)
	if err != nil {
		return nil, err
	}

	// Resolve string fields — use empty string as default when nil.
	bioShort := ""
	if req.BioShort != nil {
		bioShort = *req.BioShort
	}
	bioLong := ""
	if req.BioLong != nil {
		bioLong = *req.BioLong
	}
	techRider := ""
	if req.TechRider != nil {
		techRider = *req.TechRider
	}
	stagePlotPath := ""
	if req.StagePlotPath != nil {
		stagePlotPath = *req.StagePlotPath
	}

	var content *EPKContent
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO epk_content
				(bio_short, bio_long, tech_rider, stage_plot_path,
				 gig_highlights, press_quotes, photo_paths, section_visibility)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT DO NOTHING`,
			bioShort, bioLong, techRider, stagePlotPath,
			gigHighlightsJSON, pressQuotesJSON, photoPathsJSON, sectionVisJSON,
		); err != nil {
			return err
		}
		var err error
		content, err = scanContent(tx.QueryRow(ctx, `
			UPDATE epk_content
			SET bio_short          = CASE WHEN $9  THEN $1 ELSE bio_short          END,
			    bio_long           = CASE WHEN $10 THEN $2 ELSE bio_long           END,
			    tech_rider         = CASE WHEN $11 THEN $3 ELSE tech_rider         END,
			    stage_plot_path    = CASE WHEN $12 THEN $4 ELSE stage_plot_path    END,
			    gig_highlights     = CASE WHEN $13 THEN $5 ELSE gig_highlights     END,
			    press_quotes       = CASE WHEN $14 THEN $6 ELSE press_quotes       END,
			    photo_paths        = CASE WHEN $15 THEN $7 ELSE photo_paths        END,
			    section_visibility = CASE WHEN $16 THEN $8 ELSE section_visibility END,
			    updated_at         = now()
			RETURNING id, bio_short, bio_long, tech_rider, stage_plot_path,
			          gig_highlights, press_quotes, photo_paths, section_visibility,
			          created_at, updated_at`,
			bioShort, bioLong, techRider, stagePlotPath,
			gigHighlightsJSON, pressQuotesJSON, photoPathsJSON, sectionVisJSON,
			// $9–$16: whether each field was provided. A nil pointer/slice/map
			// means "absent from the request" and must leave the column alone;
			// previously every collection column was overwritten on every save
			// (a bio edit wiped photos and highlights), while an empty string
			// could never clear a text field.
			req.BioShort != nil, req.BioLong != nil, req.TechRider != nil, req.StagePlotPath != nil,
			req.GigHighlights != nil, req.PressQuotes != nil, req.PhotoPaths != nil, req.SectionVisibility != nil,
		))
		return err
	})
	return content, err
}

// InsertExport inserts a new epk_exports row and returns the created record.
// Writes the canonical key into BOTH the new garage_object_key column
// (migration 025 source of truth) AND the legacy minio_path column.
// The dual-write exists so that rolling migration 025 back (which
// drops garage_object_key) leaves the previous release with a usable
// object key in minio_path. The legacy column is dropped in a
// follow-up release once v1 consumers have rolled out.
func (r *Repository) InsertExport(ctx context.Context, garageObjectKey string) (*EPKExport, error) {
	var e EPKExport
	err := r.pool.QueryRow(ctx, `
		INSERT INTO epk_exports (id, minio_path, garage_object_key, created_at)
		VALUES (gen_random_uuid(), $1, $1, now())
		RETURNING id, garage_object_key, created_at`,
		garageObjectKey,
	).Scan(&e.ID, &e.GarageObjectKey, &e.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// ListExports returns all export rows ordered by created_at DESC (newest first).
// Reads the canonical garage_object_key column (migration 025).
func (r *Repository) ListExports(ctx context.Context) ([]EPKExport, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, garage_object_key, created_at
		FROM epk_exports
		ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var exports []EPKExport
	for rows.Next() {
		var e EPKExport
		if err := rows.Scan(&e.ID, &e.GarageObjectKey, &e.CreatedAt); err != nil {
			return nil, err
		}
		exports = append(exports, e)
	}
	return exports, rows.Err()
}

// DeleteExport hard-deletes an export row by ID. Returns ErrNotFound if no row matched.
func (r *Repository) DeleteExport(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM epk_exports WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// scanContent reads a single epk_content row from a pgx.Row.
func scanContent(row pgx.Row) (*EPKContent, error) {
	var c EPKContent
	var gigHighlightsJSON, pressQuotesJSON, photoPathsJSON, sectionVisJSON []byte

	err := row.Scan(
		&c.ID, &c.BioShort, &c.BioLong, &c.TechRider, &c.StagePlotPath,
		&gigHighlightsJSON, &pressQuotesJSON, &photoPathsJSON, &sectionVisJSON,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if err := json.Unmarshal(gigHighlightsJSON, &c.GigHighlights); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(pressQuotesJSON, &c.PressQuotes); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(photoPathsJSON, &c.PhotoPaths); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(sectionVisJSON, &c.SectionVisibility); err != nil {
		return nil, err
	}

	return &c, nil
}

// jsonMarshal encodes v to JSON bytes, returning "null" bytes for nil slices/maps.
func jsonMarshal(v interface{}) ([]byte, error) {
	if v == nil {
		return []byte("null"), nil
	}
	return json.Marshal(v)
}
