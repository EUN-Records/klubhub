package audience_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/klubhub/dj/api/internal/platform/envelope"
	"github.com/klubhub/dj/api/internal/platform/pgtest"
	"github.com/klubhub/dj/api/internal/platform/tenantdb"
	"github.com/klubhub/dj/api/internal/promoter/audience"
)

var testDB *pgtest.DB

func TestMain(m *testing.M) {
	flag.Parse()
	db, err := pgtest.StartPromoter()
	if err != nil {
		panic(err)
	}
	testDB = db
	code := m.Run()
	db.Close()
	os.Exit(code)
}

type fixture struct {
	svc *audience.Service
	ctx context.Context
	now time.Time
	org uuid.UUID
}

func setup(t *testing.T) fixture {
	t.Helper()
	if testing.Short() || testDB == nil {
		t.Skip("integration: postgres unavailable or -short")
	}
	org := uuid.Must(uuid.NewV7())
	if err := tenantdb.WithTenant(context.Background(), testDB.App, org, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO organizations (id, name, slug) VALUES ($1, 'Nachtwerk', $2)`, org, "nw-"+org.String()[24:])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	kek, _ := envelope.NewKEK("kek-test", raw)
	keys := envelope.NewKeyring(kek)
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	db := tenantdb.New(testDB.App)
	return fixture{
		svc: audience.NewService(db, keys, func() time.Time { return now }),
		ctx: tenantdb.ContextWithTenant(context.Background(), org),
		now: now, org: org,
	}
}

func consent(basis string) audience.ConsentInput {
	return audience.ConsentInput{Basis: basis, RecordedAt: time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC), FormText: "Sign up for our newsletter"}
}

func TestCreateContact_RoundTrips(t *testing.T) {
	f := setup(t)
	c, err := f.svc.CreateContact(f.ctx, audience.ContactInput{
		Name: "Nadia Voss", Email: "nadia@example.com", Source: audience.SourceFollow, Consent: consent(audience.BasisConsent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Nadia Voss" || c.Email != "nadia@example.com" || c.Status != audience.StatusActive {
		t.Fatalf("got %+v", c)
	}

	page, err := f.svc.ListContacts(f.ctx, audience.ContactFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Contacts) != 1 || page.Contacts[0].Name != "Nadia Voss" {
		t.Fatalf("expected the contact back decrypted, got %+v", page.Contacts)
	}
	if page.Counts.All != 1 || page.Counts.Active != 1 {
		t.Fatalf("expected counts to reflect the new active contact, got %+v", page.Counts)
	}
}

func TestListContacts_PagesWithoutConsentDetails(t *testing.T) {
	f := setup(t)
	rows := make([]audience.ImportRow, audience.PageSize+1)
	for i := range rows {
		rows[i] = audience.ImportRow{Name: fmt.Sprintf("Guest %d", i)}
	}
	in := consent(audience.BasisSoftOptIn)
	in.IP = "203.0.113.7"
	if _, err := f.svc.ImportCSV(f.ctx, rows, in, "local:test"); err != nil {
		t.Fatal(err)
	}
	first, err := f.svc.ListContacts(f.ctx, audience.ContactFilter{})
	if err != nil {
		t.Fatal(err)
	}
	last, err := f.svc.ListContacts(f.ctx, audience.ContactFilter{Offset: audience.PageSize})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Contacts) != audience.PageSize || !first.HasMore || len(last.Contacts) != 1 || last.HasMore {
		t.Fatalf("pages of %d (more %v) and %d (more %v)", len(first.Contacts), first.HasMore, len(last.Contacts), last.HasMore)
	}
	seen := map[string]bool{}
	for _, c := range append(first.Contacts, last.Contacts...) {
		seen[c.Name] = true
		if c.ConsentIP != "" || c.ConsentFormText != "" {
			t.Fatalf("the list carries consent details: %+v", c)
		}
	}
	if len(seen) != len(rows) {
		t.Fatalf("the pages hold %d different contacts, want %d", len(seen), len(rows))
	}
}

func TestCreateContact_RequiresNameOrEmail(t *testing.T) {
	f := setup(t)
	_, err := f.svc.CreateContact(f.ctx, audience.ContactInput{Source: audience.SourceCSV, Consent: consent(audience.BasisSoftOptIn)})
	var inv *audience.InvalidError
	if !errors.As(err, &inv) || inv.Field != "name" {
		t.Fatalf("want an InvalidError on name, got %v", err)
	}
}

func TestCreateContact_RejectsUnknownSource(t *testing.T) {
	f := setup(t)
	_, err := f.svc.CreateContact(f.ctx, audience.ContactInput{Name: "X", Source: "webhook", Consent: consent(audience.BasisConsent)})
	var inv *audience.InvalidError
	if !errors.As(err, &inv) || inv.Field != "source" {
		t.Fatalf("want an InvalidError on source, got %v", err)
	}
}

func TestCreateContact_DuplicateEmailIsRejected(t *testing.T) {
	f := setup(t)
	in := audience.ContactInput{Name: "Lars", Email: "lars@example.com", Source: audience.SourceRSVP, Consent: consent(audience.BasisConsent)}
	if _, err := f.svc.CreateContact(f.ctx, in); err != nil {
		t.Fatal(err)
	}
	in.Name = "Lars Again"
	if _, err := f.svc.CreateContact(f.ctx, in); !errors.Is(err, audience.ErrDuplicate) {
		t.Fatalf("want ErrDuplicate, got %v", err)
	}
}

func TestSetStatus_Unsubscribe(t *testing.T) {
	f := setup(t)
	c, err := f.svc.CreateContact(f.ctx, audience.ContactInput{
		Name: "Priya", Email: "priya@example.com", Source: audience.SourceRSVP, Consent: consent(audience.BasisConsent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SetStatus(f.ctx, c.ID, audience.StatusInput{Status: audience.StatusUnsubscribed}); err != nil {
		t.Fatal(err)
	}
	page, err := f.svc.ListContacts(f.ctx, audience.ContactFilter{Status: audience.StatusUnsubscribed})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Contacts) != 1 || page.Contacts[0].Status != audience.StatusUnsubscribed {
		t.Fatalf("expected the contact to show unsubscribed, got %+v", page.Contacts)
	}
	if page.Counts.Unsubscribed != 1 || page.Counts.Active != 0 {
		t.Fatalf("expected counts to move from active to unsubscribed, got %+v", page.Counts)
	}
}

func TestSetStatus_UnknownContact(t *testing.T) {
	f := setup(t)
	err := f.svc.SetStatus(f.ctx, uuid.New(), audience.StatusInput{Status: audience.StatusBounced})
	if !errors.Is(err, audience.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestDeleteContact_RemovesIt(t *testing.T) {
	f := setup(t)
	c, err := f.svc.CreateContact(f.ctx, audience.ContactInput{
		Name: "Tomas", Source: audience.SourceDoor, Consent: consent(audience.BasisSoftOptIn),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteContact(f.ctx, c.ID, "local:staff"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteContact(f.ctx, c.ID, "local:staff"); !errors.Is(err, audience.ErrNotFound) {
		t.Fatalf("second delete should be not-found, got %v", err)
	}
}

func TestImportCSV_SkipsDuplicatesAndInvalidRows(t *testing.T) {
	f := setup(t)
	// One valid new row, one duplicate of an existing contact, one
	// invalid row (no name and no email).
	if _, err := f.svc.CreateContact(f.ctx, audience.ContactInput{
		Name: "Existing", Email: "existing@example.com", Source: audience.SourceRSVP, Consent: consent(audience.BasisConsent),
	}); err != nil {
		t.Fatal(err)
	}
	rows := []audience.ImportRow{
		{Name: "Fresh Contact", Email: "fresh@example.com"},
		{Name: "Existing Again", Email: "existing@example.com"},
		{Phone: "not a valid identity on its own without name or email"},
	}
	res, err := f.svc.ImportCSV(f.ctx, rows, consent(audience.BasisSoftOptIn), "local:test")
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 || res.Duplicates != 1 || res.Invalid != 1 {
		t.Fatalf("got %+v", res)
	}
	page, err := f.svc.ListContacts(f.ctx, audience.ContactFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Counts.All != 2 {
		t.Fatalf("expected 2 contacts total (1 pre-existing + 1 imported), got %d", page.Counts.All)
	}
}

func TestImportCSV_RejectsBatchTooLarge(t *testing.T) {
	f := setup(t)
	rows := make([]audience.ImportRow, audience.MaxBatch+1)
	for i := range rows {
		rows[i] = audience.ImportRow{Email: "x@example.com"}
	}
	_, err := f.svc.ImportCSV(f.ctx, rows, consent(audience.BasisSoftOptIn), "local:test")
	var inv *audience.InvalidError
	if !errors.As(err, &inv) {
		t.Fatalf("want an InvalidError over the batch, got %v", err)
	}
}

func TestSegments_MatchingCountReflectsRealContacts(t *testing.T) {
	f := setup(t)
	for i, source := range []string{audience.SourceRSVP, audience.SourceRSVP, audience.SourceFollow} {
		if _, err := f.svc.CreateContact(f.ctx, audience.ContactInput{
			Name: "Guest" + string(rune('A'+i)), Source: source, Consent: consent(audience.BasisConsent),
		}); err != nil {
			t.Fatal(err)
		}
	}
	seg, err := f.svc.CreateSegment(f.ctx, audience.SegmentInput{
		Name: "RSVP'd", Filter: audience.SegmentFilter{Source: audience.SourceRSVP},
	})
	if err != nil {
		t.Fatal(err)
	}
	if seg.Matching != 2 {
		t.Fatalf("expected 2 RSVP contacts to match, got %d", seg.Matching)
	}

	segs, err := f.svc.ListSegments(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) != 1 || segs[0].Matching != 2 {
		t.Fatalf("got %+v", segs)
	}
}

func TestSegments_DuplicateNameRejected(t *testing.T) {
	f := setup(t)
	in := audience.SegmentInput{Name: "VIPs", Filter: audience.SegmentFilter{Status: audience.StatusActive}}
	if _, err := f.svc.CreateSegment(f.ctx, in); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateSegment(f.ctx, in); !errors.Is(err, audience.ErrSegmentExists) {
		t.Fatalf("want ErrSegmentExists, got %v", err)
	}
}

func TestSegments_DeleteWithCampaignRejected(t *testing.T) {
	f := setup(t)
	seg, err := f.svc.CreateSegment(f.ctx, audience.SegmentInput{Name: "Early birds", Filter: audience.SegmentFilter{Status: audience.StatusActive}})
	if err != nil {
		t.Fatal(err)
	}
	// A campaign referencing the segment makes the FK RESTRICT bite (migration 00019).
	if err := tenantdb.WithTenant(context.Background(), testDB.App, f.org, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			`INSERT INTO marketing_campaigns (id, tenant_id, segment_id, subject, body) VALUES ($1, $2, $3, 'Lineup', 'Hi')`,
			uuid.Must(uuid.NewV7()), f.org, seg.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteSegment(f.ctx, seg.ID); !errors.Is(err, audience.ErrSegmentInUse) {
		t.Fatalf("want ErrSegmentInUse, got %v", err)
	}
}

func TestSegments_SinceDaysFilter(t *testing.T) {
	f := setup(t)
	if _, err := f.svc.CreateContact(f.ctx, audience.ContactInput{
		Name: "Recent", Source: audience.SourceDoor, Consent: consent(audience.BasisSoftOptIn),
	}); err != nil {
		t.Fatal(err)
	}
	within := 30
	seg, err := f.svc.CreateSegment(f.ctx, audience.SegmentInput{Name: "New", Filter: audience.SegmentFilter{SinceDays: &within}})
	if err != nil {
		t.Fatal(err)
	}
	if seg.Matching != 1 {
		t.Fatalf("expected the just-created contact to match a 30-day window, got %d", seg.Matching)
	}
}

func TestWriteCSV_NeutralisesFormulaInjection(t *testing.T) {
	var buf bytes.Buffer
	if err := audience.WriteCSV(&buf, []audience.Contact{{Name: "=cmd|' /C calc'!A1", Email: "a@b.com", Status: "active", Source: "csv"}}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !bytes.Contains(buf.Bytes(), []byte("'=cmd")) {
		t.Fatalf("expected the leading = to be neutralised, got %q", out)
	}
}

func TestSegmentFilter_RejectsUnknownStatusAndSource(t *testing.T) {
	f := setup(t)
	_, err := f.svc.CreateSegment(f.ctx, audience.SegmentInput{Name: "Bad", Filter: audience.SegmentFilter{Status: "vip"}})
	var inv *audience.InvalidError
	if !errors.As(err, &inv) || inv.Field != "filter.status" {
		t.Fatalf("want an InvalidError on filter.status, got %v", err)
	}
}

func TestUpdateContact_RoundTrips(t *testing.T) {
	f := setup(t)
	c, err := f.svc.CreateContact(f.ctx, audience.ContactInput{
		Name: "Nadia Voss", Email: "nadia@example.com", Source: audience.SourceFollow, Consent: consent(audience.BasisConsent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SetStatus(f.ctx, c.ID, audience.StatusInput{Status: audience.StatusBounced}); err != nil {
		t.Fatal(err)
	}
	updated, err := f.svc.UpdateContact(f.ctx, c.ID, audience.ContactInput{Name: "Nadia V.", Email: c.Email, Source: c.Source})
	if err != nil {
		t.Fatal(err)
	}
	// The UPDATE only touches identity columns, but the response must carry
	// the full contact — status, consent and timestamps — not just what it
	// wrote, or the frontend store (which merges this over its cached copy)
	// would blank them out.
	if updated.Name != "Nadia V." {
		t.Fatalf("want the new name, got %q", updated.Name)
	}
	if updated.Status != audience.StatusBounced {
		t.Fatalf("want the status set before this update preserved, got %q", updated.Status)
	}
	if updated.ConsentBasis != audience.BasisConsent || updated.ConsentRecordedAt.IsZero() {
		t.Fatalf("want the original consent record preserved, got %+v", updated)
	}
	if updated.CreatedAt.IsZero() || updated.UpdatedAt.IsZero() {
		t.Fatalf("want non-zero timestamps, got %+v", updated)
	}
}

func TestUpdateContact_DuplicateEmailIsRejected(t *testing.T) {
	f := setup(t)
	if _, err := f.svc.CreateContact(f.ctx, audience.ContactInput{
		Name: "Lars", Email: "lars@example.com", Source: audience.SourceRSVP, Consent: consent(audience.BasisConsent),
	}); err != nil {
		t.Fatal(err)
	}
	other, err := f.svc.CreateContact(f.ctx, audience.ContactInput{
		Name: "Priya", Email: "priya@example.com", Source: audience.SourceRSVP, Consent: consent(audience.BasisConsent),
	})
	if err != nil {
		t.Fatal(err)
	}
	// Editing "other" to Lars's email must be rejected as a conflict, not
	// misreported as the contact being edited having vanished.
	_, err = f.svc.UpdateContact(f.ctx, other.ID, audience.ContactInput{Name: other.Name, Email: "lars@example.com", Source: other.Source})
	if !errors.Is(err, audience.ErrDuplicate) {
		t.Fatalf("want ErrDuplicate, got %v", err)
	}
}

func TestUpdateContact_UnknownContact(t *testing.T) {
	f := setup(t)
	_, err := f.svc.UpdateContact(f.ctx, uuid.New(), audience.ContactInput{Name: "Nobody", Source: audience.SourceCSV})
	if !errors.Is(err, audience.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestDeleteContact_AuditsAsAllowed(t *testing.T) {
	f := setup(t)
	c, err := f.svc.CreateContact(f.ctx, audience.ContactInput{
		Name: "Tomas", Source: audience.SourceDoor, Consent: consent(audience.BasisSoftOptIn),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteContact(f.ctx, c.ID, "local:staff"); err != nil {
		t.Fatal(err)
	}
	// A successful, legitimate deletion must not be logged as if it were
	// denied — that would corrupt the compliance audit trail.
	var decision string
	if err := testDB.Owner.QueryRow(context.Background(),
		`SELECT decision FROM audit_log WHERE action = 'audience.contact_deleted' AND tenant_id = $1`, f.org).Scan(&decision); err != nil {
		t.Fatal(err)
	}
	if decision != "allow" {
		t.Fatalf("want decision=allow, got %q", decision)
	}
}

func TestImportCSV_AuditsAsAllowed(t *testing.T) {
	f := setup(t)
	res, err := f.svc.ImportCSV(f.ctx, []audience.ImportRow{{Name: "Fresh", Email: "fresh@example.com"}}, consent(audience.BasisSoftOptIn), "local:staff")
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 {
		t.Fatalf("got %+v", res)
	}
	var decision, actorID string
	if err := testDB.Owner.QueryRow(context.Background(),
		`SELECT decision, actor_id FROM audit_log WHERE action = 'audience.imported' AND tenant_id = $1`, f.org).Scan(&decision, &actorID); err != nil {
		t.Fatal(err)
	}
	if decision != "allow" {
		t.Fatalf("want decision=allow, got %q", decision)
	}
	if actorID != "local:staff" {
		t.Fatalf("want the import's actor recorded, got %q", actorID)
	}
}

func TestImportCSV_DuplicateWithinBatch(t *testing.T) {
	f := setup(t)
	rows := []audience.ImportRow{
		{Name: "First", Email: "same@example.com"},
		{Name: "Second", Email: "same@example.com"},
	}
	res, err := f.svc.ImportCSV(f.ctx, rows, consent(audience.BasisSoftOptIn), "local:test")
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 || res.Duplicates != 1 {
		t.Fatalf("want one added and one duplicate within the same batch, got %+v", res)
	}
	page, err := f.svc.ListContacts(f.ctx, audience.ContactFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Counts.All != 1 {
		t.Fatalf("want exactly one contact, got %d", page.Counts.All)
	}
}
