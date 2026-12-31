package outreach

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/klubhub/dj/api/internal/platform/tenantdb"
)

// outreachTables lists the tenant tables of this package, rows that point at
// another table first.
var outreachTables = []string{"outreach_requests", "outreach_suppressions", "outreach_templates", "outreach_availability_slots"}

// outreachBook is one DJ's data, with a row in every outreach table.
type outreachBook struct {
	tenant, contact, export uuid.UUID
	slot                    *Slot
	template                *Template
	suppression             *Suppression
	request                 *Request
}

// seedOutreach gives a new DJ the same slot, template name, default template
// and suppressed address as every other DJ it is called for.
func seedOutreach(t *testing.T, r *rig, name string) (context.Context, outreachBook) {
	t.Helper()
	b := outreachBook{tenant: uuid.New()}
	ctx := tenantdb.ContextWithTenant(context.Background(), b.tenant)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := testDB.Exec(`INSERT INTO tenants (id, name) VALUES ($1, $2)`, b.tenant, name)
	must(err)
	t.Cleanup(func() {
		for _, table := range append(append([]string{}, outreachTables...), "epk_exports", "email_messages", "contacts", "user_settings") {
			if _, err := testDB.Exec(`DELETE FROM `+table+` WHERE tenant_id = $1`, b.tenant); err != nil {
				t.Errorf("clean up %s: %v", table, err)
			}
		}
		if _, err := testDB.Exec(`DELETE FROM tenants WHERE id = $1`, b.tenant); err != nil {
			t.Errorf("clean up tenant: %v", err)
		}
	})
	_, err = testPool.Exec(ctx, `INSERT INTO user_settings (contact_info) VALUES ('{"name":"Integration DJ","email":"dj@klubhub.example"}')`)
	must(err)
	must(testPool.QueryRow(ctx, `INSERT INTO contacts (name, email, type, city) VALUES ($1, 'club@isolation.example', 'promoter', 'Isolation City') RETURNING id`,
		name).Scan(&b.contact))
	b.slot, err = r.repo.CreateSlot(ctx, &SlotCreate{Date: Date(time.Now().AddDate(0, 4, 0)), City: "Isolation City", Country: "DE", Genres: []string{"techno"}})
	must(err)
	b.template, err = r.repo.CreateTemplate(ctx, &TemplateCreate{Name: "My copy", Subject: name, Body: name, IsDefault: true})
	must(err)
	b.suppression, err = r.repo.AddSuppression(ctx, &SuppressionCreate{Email: "stop@isolation.example", Reason: name})
	must(err)
	b.request, err = r.svc.SendRequest(ctx, &SendRequestInput{ContactID: b.contact, AvailabilitySlotID: &b.slot.ID})
	must(err)
	must(testPool.QueryRow(ctx, `INSERT INTO epk_exports (minio_path) VALUES ('') RETURNING id`).Scan(&b.export))
	_, err = testPool.Exec(ctx, `UPDATE outreach_requests SET epk_export_id = $1`, b.export)
	must(err)
	return ctx, b
}

// DJ B must not see, change, use or count DJ A's outreach, even knowing the
// ids. A cap of one request a day shows that each DJ has their own.
func TestIntegration_OutreachIsIsolatedPerTenant(t *testing.T) {
	r := newRig(t, 1)
	ctxA, a := seedOutreach(t, r, "DJ A")
	ctxB, b := seedOutreach(t, r, "DJ B")
	refused := func(what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("B %s: err = %v, want %v", what, err, want)
		}
	}
	if b.request.Subject != "DJ B" || *b.request.TemplateID != b.template.ID {
		t.Errorf("B's request used subject %q and template %v, want B's default", b.request.Subject, b.request.TemplateID)
	}
	_, err := r.svc.SendRequest(ctxB, &SendRequestInput{ContactID: b.contact})
	refused("sent past their own cap", err, ErrRateLimited)

	_, err = r.repo.GetSlot(ctxB, a.slot.ID)
	refused("read A's slot", err, ErrNotFound)
	refused("deleted A's slot", r.repo.DeleteSlot(ctxB, a.slot.ID), ErrNotFound)
	_, err = r.repo.GetTemplate(ctxB, a.template.ID)
	refused("read A's template", err, ErrNotFound)
	_, err = r.repo.UpdateTemplate(ctxB, a.template.ID, &TemplateUpdate{Version: a.template.Version})
	refused("updated A's template", err, ErrNotFound)
	refused("deleted A's template", r.repo.DeleteTemplate(ctxB, a.template.ID), ErrNotFound)
	_, err = r.repo.GetRequest(ctxB, a.request.ID)
	refused("read A's request", err, ErrNotFound)
	refused("changed A's request", r.repo.UpdateRequestSent(ctxB, a.request.ID, nil, "failed", nil), ErrNotFound)
	refused("lifted A's suppression", r.repo.DeleteSuppression(ctxB, a.suppression.ID), ErrNotFound)
	_, err = r.svc.SendRequest(ctxB, &SendRequestInput{ContactID: a.contact})
	refused("wrote to A's contact", err, ErrNotFound)
	_, err = r.repo.GetEPKExport(ctxB, a.export)
	refused("read A's EPK export", err, ErrNotFound)
	if got, err := r.repo.GetDefaultTemplate(ctxA); err != nil || got.ID != a.template.ID {
		t.Errorf("A's default template = %+v, err = %v", got, err)
	}

	// Suppressing an address twice returns the DJ's own row, and an address
	// that only A suppressed stays open to B.
	if got, err := r.repo.AddSuppression(ctxB, &SuppressionCreate{Email: b.suppression.Email}); err != nil || got.ID != b.suppression.ID {
		t.Errorf("B's repeated suppression = %+v, err = %v", got, err)
	}
	if _, err := r.repo.AddSuppression(ctxA, &SuppressionCreate{Email: "club@isolation.example"}); err != nil {
		t.Fatal(err)
	}
	for _, dj := range []struct {
		name string
		ctx  context.Context
		want int
	}{{"A", ctxA, 0}, {"B", ctxB, 1}} {
		if got, err := r.repo.MatchContacts(dj.ctx, "Isolation City"); err != nil || len(got) != dj.want {
			t.Errorf("%s matched %d contacts, want %d, err = %v", dj.name, len(got), dj.want, err)
		}
	}

	// Every table, below the repository.
	for _, table := range outreachTables {
		var foreign int
		if err := testPool.QueryRow(ctxB, `SELECT count(*) FROM `+table+` WHERE tenant_id <> $1`, b.tenant).Scan(&foreign); err != nil || foreign != 0 {
			t.Errorf("%s: B sees %d rows of others, err = %v", table, foreign, err)
		}
		_, err := testPool.Exec(ctxB, `UPDATE `+table+` SET tenant_id = $1`, a.tenant)
		wantPgError(t, table+": B gave a row to A", err, "42501", "")
	}
}

// Foreign key checks bypass row level security, so each key must include the
// tenant: DJ B's request cannot point at DJ A's rows.
func TestIntegration_OutreachRequestsCannotPointAtAnotherTenant(t *testing.T) {
	r := newRig(t, 1)
	ctxA, a := seedOutreach(t, r, "DJ A")
	ctxB, b := seedOutreach(t, r, "DJ B")
	for column, target := range map[string]uuid.UUID{
		"contact_id":           a.contact,
		"availability_slot_id": a.slot.ID,
		"template_id":          a.template.ID,
		"epk_export_id":        a.export,
		"email_message_id":     *a.request.EmailMessageID,
	} {
		_, err := testPool.Exec(ctxB, `UPDATE outreach_requests SET `+column+` = $1 WHERE id = $2`, target, b.request.ID)
		wantPgError(t, column, err, "23503", "outreach_requests_"+column+"_fkey")
	}

	// Deleting what a request points at clears the link and keeps the request.
	for table, id := range map[string]uuid.UUID{
		"outreach_availability_slots": a.slot.ID, "outreach_templates": a.template.ID, "epk_exports": a.export, "email_messages": *a.request.EmailMessageID,
	} {
		if _, err := testPool.Exec(ctxA, `DELETE FROM `+table+` WHERE id = $1`, id); err != nil {
			t.Errorf("delete from %s: %v", table, err)
		}
	}
	got, err := r.repo.GetRequest(ctxA, a.request.ID)
	if err != nil {
		t.Fatalf("A lost the request: %v", err)
	}
	if got.AvailabilitySlotID != nil || got.TemplateID != nil || got.EPKExportID != nil || got.EmailMessageID != nil {
		t.Errorf("A's request still links to deleted rows: %+v", got)
	}
}

func wantPgError(t *testing.T, what string, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Errorf("%s: err = %v, want %s %s", what, err, code, constraint)
	}
}
