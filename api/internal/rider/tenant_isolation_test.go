package rider

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/klubhub/dj/api/internal/platform/tenantdb"
)

// riderBook is one DJ's data: a template, and a gig with a rider made from it.
type riderBook struct {
	tenant, gig uuid.UUID
	template    *RiderTemplate
	attachment  *RiderAttachment
}

// seedRiders gives a new DJ a template with the same name as every other DJ's.
func seedRiders(t *testing.T, repo *Repository) (context.Context, riderBook) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	b := riderBook{tenant: uuid.New()}
	ctx := tenantdb.ContextWithTenant(context.Background(), b.tenant)
	_, err := testDB.Exec(`INSERT INTO tenants (id, name) VALUES ($1, 'isolation test')`, b.tenant)
	must(err)
	t.Cleanup(func() {
		for _, sql := range []string{
			`DELETE FROM rider_attachments WHERE tenant_id = $1`, `DELETE FROM rider_templates WHERE tenant_id = $1`,
			`DELETE FROM gigs WHERE tenant_id = $1`, `DELETE FROM tenants WHERE id = $1`,
		} {
			if _, err := testDB.Exec(sql, b.tenant); err != nil {
				t.Errorf("%s: %v", sql, err)
			}
		}
	})
	must(testPool.QueryRow(ctx, `INSERT INTO gigs (date) VALUES (now()) RETURNING id`).Scan(&b.gig))
	b.template, err = repo.CreateTemplate(ctx, CreateTemplateInput{Name: "Club rider", RiderSectionValues: RiderSectionValues{Technical: "own"}})
	must(err)
	b.attachment, err = repo.CreateAttachment(ctx, CreateAttachmentInput{GigID: b.gig, TemplateID: &b.template.ID, RiderSectionValues: RiderSectionValues{Technical: "own"}})
	must(err)
	return ctx, b
}

// DJ B must not see, change or use DJ A's riders, even knowing the ids.
func TestIntegration_RidersAreIsolatedPerTenant(t *testing.T) {
	repo := requireIntegration(t)
	ctxA, a := seedRiders(t, repo)
	ctxB, b := seedRiders(t, repo)
	var gigB uuid.UUID // a gig of B without a rider
	if err := testPool.QueryRow(ctxB, `INSERT INTO gigs (date) VALUES (now()) RETURNING id`).Scan(&gigB); err != nil {
		t.Fatal(err)
	}

	patch := RiderSectionPatch{Technical: ptr("changed by B")}
	_, getTemplate := repo.GetTemplate(ctxB, a.template.ID)
	_, updateTemplate := repo.UpdateTemplate(ctxB, a.template.ID, UpdateTemplateInput{RiderSectionPatch: patch, UpdatedAt: a.template.UpdatedAt})
	_, getByGig := repo.GetAttachmentByGig(ctxB, a.gig)
	_, getAttachment := repo.GetAttachment(ctxB, a.attachment.ID)
	_, updateAttachment := repo.UpdateAttachment(ctxB, a.attachment.ID, UpdateAttachmentInput{RiderSectionPatch: patch, UpdatedAt: a.attachment.UpdatedAt})
	_, useGig := repo.CreateAttachment(ctxB, CreateAttachmentInput{GigID: a.gig})
	_, useTemplate := repo.CreateAttachment(ctxB, CreateAttachmentInput{GigID: gigB, TemplateID: &a.template.ID})
	for what, err := range map[string]error{
		"read A's template":              getTemplate,
		"updated A's template":           updateTemplate,
		"deleted A's template":           repo.SoftDeleteTemplate(ctxB, a.template.ID),
		"read the rider of A's gig":      getByGig,
		"read A's rider":                 getAttachment,
		"updated A's rider":              updateAttachment,
		"deleted A's rider":              repo.SoftDeleteAttachment(ctxB, a.attachment.ID),
		"added a rider to A's gig":       useGig,
		"made a rider from A's template": useTemplate,
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("B %s: err = %v, want ErrNotFound", what, err)
		}
	}
	if got, err := repo.ListTemplates(ctxB); err != nil || len(got) != 1 || got[0].ID != b.template.ID {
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
	wantPgError("B's rider points at A's gig", "23503", "rider_attachments_gig_id_fkey",
		`INSERT INTO rider_attachments (gig_id, deleted_at) VALUES ($1, now())`, a.gig) // deleted: skips the one-per-gig index
	wantPgError("B's rider points at A's template", "23503", "rider_attachments_template_id_fkey",
		`UPDATE rider_attachments SET template_id = $1`, a.template.ID)
	for _, table := range []string{"rider_templates", "rider_attachments"} {
		wantPgError(table+": B gave a row to A", "42501", "", `UPDATE `+table+` SET tenant_id = $1`, a.tenant)
		var foreign int
		if err := testPool.QueryRow(ctxB, `SELECT count(*) FROM `+table+` WHERE tenant_id <> $1`, b.tenant).Scan(&foreign); err != nil || foreign != 0 {
			t.Errorf("%s: B sees %d rows of others, err = %v", table, foreign, err)
		}
	}

	// Template names are unique per DJ: B's second "club rider" is refused.
	if _, err := repo.CreateTemplate(ctxB, CreateTemplateInput{Name: "club RIDER"}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("B's duplicate name: err = %v, want ErrInvalidInput", err)
	}

	// A's riders are unchanged. Removing the template row clears only the link.
	if got, err := repo.GetTemplate(ctxA, a.template.ID); err != nil || *got != *a.template {
		t.Errorf("A's template = %+v, err = %v", got, err)
	}
	if _, err := testPool.Exec(ctxA, `DELETE FROM rider_templates WHERE id = $1`, a.template.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.GetAttachmentByGig(ctxA, a.gig); err != nil || got.TemplateID != nil || got.Technical != "own" {
		t.Errorf("A's rider = %+v, err = %v", got, err)
	}
}
