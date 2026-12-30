package tracklist

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/klubhub/dj/api/internal/platform/tenantdb"
)

// seedTracklist creates a DJ with a gig and a tracklist of one track.
func seedTracklist(t *testing.T, repo *Repository, name string) (ctx context.Context, tenant, gig uuid.UUID, tl *Tracklist, track *Track) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tenant = uuid.New()
	ctx = tenantdb.ContextWithTenant(context.Background(), tenant)
	_, err := testDB.Exec(`INSERT INTO tenants (id, name) VALUES ($1, $2)`, tenant, name)
	must(err)
	t.Cleanup(func() {
		for _, sql := range []string{
			`DELETE FROM gigs WHERE tenant_id = $1`, `DELETE FROM tracks WHERE tenant_id = $1`,
			`DELETE FROM tracklists WHERE tenant_id = $1`, `DELETE FROM tenants WHERE id = $1`,
		} {
			if _, err := testDB.Exec(sql, tenant); err != nil {
				t.Errorf("%s: %v", sql, err)
			}
		}
	})
	must(testPool.QueryRow(ctx, `INSERT INTO gigs (date) VALUES (now()) RETURNING id`).Scan(&gig))
	tl = &Tracklist{ID: uuid.New(), Title: name, VisibleFields: `[]`}
	must(repo.Create(ctx, tl, nil))
	track, err = repo.AddTrack(ctx, tl.ID, CreateTrackRequest{Title: name})
	must(err)
	return ctx, tenant, gig, tl, track
}

// DJ B must not see, change or link DJ A's tracklists, even knowing the ids.
func TestIntegration_TracklistsAreIsolatedPerTenant(t *testing.T) {
	if testPool == nil {
		t.Skip("postgres unavailable")
	}
	repo := NewRepository(testPool)
	ctxA, tenantA, gigA, a, trackA := seedTracklist(t, repo, "DJ A")
	ctxB, tenantB, gigB, b, _ := seedTracklist(t, repo, "DJ B")
	title := "changed by B"

	_, _, err := repo.Get(ctxB, a.ID)
	_, gigsErr := repo.LinkedGigs(ctxB, a.ID)
	_, addErr := repo.AddTrack(ctxB, a.ID, CreateTrackRequest{Title: title})
	for what, err := range map[string]error{
		"read A's tracklist":         err,
		"read A's linked gigs":       gigsErr,
		"added a track":              addErr,
		"renamed A's tracklist":      repo.UpdateTitle(ctxB, a.ID, title),
		"reordered A's tracks":       repo.ReorderTracks(ctxB, a.ID, []uuid.UUID{trackA.ID}),
		"updated A's track":          repo.UpdateTrack(ctxB, a.ID, trackA.ID, UpdateTrackRequest{Title: &title}),
		"changed A's artwork status": repo.UpdateArtworkStatus(ctxB, trackA.ID, ArtworkFetched, "x", "x"),
		"replaced A's artwork":       repo.SaveManualArtwork(ctxB, trackA.ID, "x"),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("B %s: err = %v, want ErrNotFound", what, err)
		}
	}
	if err := repo.SoftDelete(ctxB, a.ID); err != nil { // deleting what is not there is no error
		t.Error(err)
	}
	if got, err := repo.List(ctxB); err != nil || len(got) != 1 || got[0].ID != b.ID || got[0].TrackCount != 1 {
		t.Errorf("B listed %+v, err = %v", got, err)
	}

	wantPgError := func(what, code, constraint, sql string, args ...any) {
		t.Helper()
		_, err := testPool.Exec(ctxB, sql, args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != constraint {
			t.Errorf("%s: err = %v, want %s %s", what, err, code, constraint)
		}
	}
	// Foreign key checks bypass row level security, so the keys carry the tenant.
	wantPgError("B put a track in A's tracklist", "23503", "tracks_tracklist_id_fkey",
		`INSERT INTO tracks (tracklist_id, position, title) VALUES ($1, 99, 'x')`, a.ID)
	wantPgError("B linked A's tracklist to a gig", "23503", "tracklist_gigs_tracklist_id_fkey",
		`INSERT INTO tracklist_gigs (gig_id, tracklist_id) VALUES ($1, $2)`, gigB, a.ID)
	for _, table := range []string{"tracklists", "tracks"} {
		wantPgError(table+": B gave a row to A", "42501", "", `UPDATE `+table+` SET tenant_id = $1`, tenantA)
		var foreign int
		if err := testPool.QueryRow(ctxB, `SELECT count(*) FROM `+table+` WHERE tenant_id <> $1`, tenantB).Scan(&foreign); err != nil || foreign != 0 {
			t.Errorf("%s: B sees %d rows of others, err = %v", table, foreign, err)
		}
	}

	// A still has everything, unchanged, and can link it to a gig.
	got, tracks, err := repo.Get(ctxA, a.ID)
	if err != nil || got.Title != "DJ A" || len(tracks) != 1 || tracks[0].Title != "DJ A" || tracks[0].ArtworkURL != "" {
		t.Fatalf("A's tracklist = %+v %+v, err = %v", got, tracks, err)
	}
	if _, err := testPool.Exec(ctxA, `INSERT INTO tracklist_gigs (gig_id, tracklist_id) VALUES ($1, $2)`, gigA, a.ID); err != nil {
		t.Fatal(err)
	}
	if gigs, err := repo.LinkedGigs(ctxA, a.ID); err != nil || len(gigs) != 1 || gigs[0].ID != gigA {
		t.Errorf("A's linked gigs = %+v, err = %v", gigs, err)
	}
}
