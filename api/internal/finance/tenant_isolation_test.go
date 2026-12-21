package finance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/klubhub/dj/api/internal/contact"
	"github.com/klubhub/dj/api/internal/platform/tenantdb"
)

// financeTables lists the tenant tables of this package, rows that point at
// another table first.
var financeTables = []string{"finance_entry_reconciliations", "finance_entry_attachments", "finance_entries",
	"payments", "invoice_lines", "invoices", "billing_profiles", "agreement_instances", "agreement_templates",
	"email_messages", "documents"}

// financeBooks is one DJ's data, with at least one row in every finance table.
type financeBooks struct {
	tenant, gig, contact, recon uuid.UUID
	issued                      *Invoice // open, one deposit
	corrected                   *CreditNoteResult
	payment                     *Payment
	entry                       *Entry
	attachment                  *StoredAttachment
	document                    *Document
	email                       *EmailMessage
	template                    *AgreementTemplate
	agreement                   *AgreementInstance
}

func seedFinanceBooks(t *testing.T, name string) (context.Context, financeBooks) {
	t.Helper()
	b := financeBooks{tenant: uuid.New()}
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
		// Documents cannot be deleted; only the table's owner can lift that.
		if _, err := testDB.Exec(`ALTER TABLE documents DISABLE TRIGGER documents_immutable`); err != nil {
			t.Error(err)
		}
		defer func() {
			if _, err := testDB.Exec(`ALTER TABLE documents ENABLE TRIGGER documents_immutable`); err != nil {
				t.Error(err)
			}
		}()
		for _, table := range append(append([]string{}, financeTables...), "gigs", "contacts") {
			if _, err := testDB.Exec(`DELETE FROM `+table+` WHERE tenant_id = $1`, b.tenant); err != nil {
				t.Errorf("clean up %s: %v", table, err)
			}
		}
		if _, err := testDB.Exec(`DELETE FROM tenants WHERE id = $1`, b.tenant); err != nil {
			t.Errorf("clean up tenant: %v", err)
		}
	})

	billing := NewService(NewRepository(testPool))
	profile, err := billing.Get(ctx)
	must(err)
	_, err = billing.Update(ctx, &UpdateBillingProfileRequest{
		LegalName: name, EntityKind: EntityKindSoleTrader, TaxID: "DE123456789", TaxIDKind: TaxIDKindVAT,
		ContactEmail: "billing@example.com", AddressLine1: "Street 1", AddressCity: "Berlin", AddressPostal: "10179",
		AddressCountry: "DE", Jurisdiction: "DE", DefaultCurrency: "EUR", DefaultVATRateBps: 1900, UpdatedAt: profile.UpdatedAt,
	})
	must(err)
	c, err := contact.NewRepository(testPool).Create(ctx, &contact.ContactCreate{Name: name, Type: contact.ContactTypePromoter})
	must(err)
	b.contact = c.ID
	must(testPool.QueryRow(ctx, `INSERT INTO gigs (date, fee_amount, fee_currency) VALUES ('2026-10-03T21:00:00Z', 250, 'EUR') RETURNING id`).Scan(&b.gig))

	invoices := newTestInvoiceService()
	issue := func() *Invoice {
		t.Helper()
		customer := hamburgClub()
		customer.ContactID = &b.contact
		draft, err := invoices.CreateDraft(ctx, b.gig, CreateInvoiceRequest{GigID: b.gig, NumberPrefix: "ISO", Customer: customer})
		must(err)
		inv, err := invoices.Issue(ctx, draft.ID, IssueInvoiceRequest{UpdatedAt: draft.UpdatedAt})
		must(err)
		return inv
	}
	b.issued = issue()
	original := issue()
	b.corrected, err = invoices.Correct(ctx, original.ID, CorrectInvoiceRequest{Reason: "wrong date", UpdatedAt: original.UpdatedAt})
	must(err)
	b.payment, err = NewPaymentRepository(testPool).Create(ctx, b.issued.ID, CreatePaymentRequest{Currency: "EUR", AmountMinor: 100, Kind: PaymentKindDeposit})
	must(err)

	b.entry, err = NewEntryRepository(testPool).Create(ctx, CreateEntryRequest{Kind: EntryKindExpense, AmountMinor: 500, Currency: "EUR",
		Category: "travel", EntryDate: "2026-10-03", Notes: name, GigID: &b.gig})
	must(err)
	b.attachment, err = NewAttachmentRepository(testPool).Create(ctx, NewAttachment{EntryID: b.entry.ID, StorageKey: "isolation/" + b.tenant.String(),
		Filename: "receipt.pdf", MimeType: "application/pdf", SizeBytes: 1, ChecksumSHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"})
	must(err)
	must(testPool.QueryRow(ctx, `INSERT INTO finance_entry_reconciliations
		(gig_id, entry_id, reason, allowed_actions, gig_amount_minor, gig_currency, gig_payment_status, entry_updated_at)
		VALUES ($1, $2, 'fee_changed', '{update,keep}', 100, 'EUR', 'paid', now()) RETURNING id`, b.gig, b.entry.ID).Scan(&b.recon))

	b.document, err = NewDocumentRepository(testPool).CreateWithDetails(ctx, CreateDocumentRequest{OwnerType: DocumentOwnerInvoice, OwnerID: b.issued.ID,
		Kind: DocumentKindInvoicePDF, Filename: "invoice.pdf", MimeType: "application/pdf"},
		CreateDocumentDetails{StorageKey: "isolation/" + b.issued.ID.String(), SizeBytes: 1, ChecksumSHA256: "x"})
	must(err)
	b.email, err = NewEmailRepository(testPool).Create(ctx, &EmailMessage{Kind: "invoice_issued", OwnerType: "invoice", OwnerID: &b.issued.ID,
		FromEmail: "dj@example.com", ToEmail: "club@example.com", Subject: name, Body: name, Status: EmailStatusQueued})
	must(err)
	b.template, err = NewAgreementTemplateRepository(testPool).Create(ctx, CreateAgreementTemplateRequest{Name: "Standard terms", ContentMD: name})
	must(err)
	b.agreement, err = NewAgreementInstanceRepository(testPool).Create(ctx, CreateAgreementInstanceRequest{TemplateID: b.template.ID, GigID: b.gig}, name, 1)
	must(err)
	return ctx, b
}

// Each DJ has a billing profile and a series of invoice numbers of their own.
func TestIntegration_BillingProfileAndNumbersArePerTenant(t *testing.T) {
	requirePG(t)
	ctxA, a := seedFinanceBooks(t, "DJ A")
	ctxB, b := seedFinanceBooks(t, "DJ B")
	for _, dj := range []struct {
		ctx   context.Context
		name  string
		books financeBooks
	}{{ctxA, "DJ A", a}, {ctxB, "DJ B", b}} {
		profile, err := NewRepository(testPool).Get(dj.ctx)
		if err != nil || profile.LegalName != dj.name {
			t.Errorf("%s reads billing profile %+v, err = %v", dj.name, profile, err)
		}
		if seq := dj.books.issued.NumberSeq; seq == nil || *seq != 1 {
			t.Errorf("%s's first invoice has number %v, want 1", dj.name, seq)
		}
	}
	if *a.issued.InvoiceNumber != *b.issued.InvoiceNumber {
		t.Errorf("numbers differ: %s and %s", *a.issued.InvoiceNumber, *b.issued.InvoiceNumber)
	}
}

// DJ B must not see or change DJ A's invoices, payments, finance entries,
// documents, emails and agreements, even knowing their ids.
func TestIntegration_FinanceIsIsolatedPerTenant(t *testing.T) {
	requirePG(t)
	ctxA, a := seedFinanceBooks(t, "DJ A")
	ctxB, b := seedFinanceBooks(t, "DJ B")
	invoices, entries := newTestInvoiceService(), NewEntryRepository(testPool)
	payments, attachments := NewPaymentRepository(testPool), NewAttachmentRepository(testPool)
	refused := func(what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("B %s: err = %v, want %v", what, err, want)
		}
	}

	_, _, err := invoices.GetByID(ctxB, a.issued.ID)
	refused("read A's invoice", err, ErrInvoiceNotFound)
	_, err = invoices.Pay(ctxB, a.issued.ID, PayInvoiceRequest{PaidAt: time.Now(), UpdatedAt: a.issued.UpdatedAt})
	refused("marked A's invoice paid", err, ErrInvoiceNotFound)
	_, err = invoices.CreditNote(ctxB, a.issued.ID, CreditNoteRequest{Reason: "by B", UpdatedAt: a.issued.UpdatedAt})
	refused("credited A's invoice", err, ErrInvoiceNotFound)
	draft := a.corrected.Replacement
	_, err = invoices.Cancel(ctxB, draft.ID, CancelInvoiceRequest{UpdatedAt: draft.UpdatedAt})
	refused("cancelled A's draft", err, ErrInvoiceNotFound)
	_, err = invoices.Issue(ctxB, draft.ID, IssueInvoiceRequest{UpdatedAt: draft.UpdatedAt})
	refused("issued A's draft", err, ErrInvoiceNotFound)
	list, err := invoices.List(ctxB, InvoiceFilter{})
	if err != nil || len(list) != 4 {
		t.Errorf("B listed %d invoices, want their own 4, err = %v", len(list), err)
	}
	sums, err := invoices.Summaries(ctxB)
	if err != nil || sums["EUR"].IssuedCount != 1 {
		t.Errorf("B's summary = %+v, err = %v", sums, err)
	}

	_, err = payments.GetByID(ctxB, a.payment.ID)
	refused("read A's payment", err, ErrPaymentNotFound)
	_, err = payments.Create(ctxB, a.issued.ID, CreatePaymentRequest{Currency: "EUR", AmountMinor: 1, Kind: PaymentKindPayment})
	refused("paid A's invoice", err, ErrPaymentInvoiceNotFound)
	_, err = payments.Update(ctxB, a.payment.ID, UpdatePaymentRequest{Status: a.payment.Status, UpdatedAt: a.payment.UpdatedAt})
	refused("updated A's payment", err, ErrPaymentNotFound)

	_, err = entries.Get(ctxB, a.entry.ID)
	refused("read A's entry", err, ErrEntryNotFound)
	refused("deleted A's entry", entries.Delete(ctxB, a.entry.ID, a.entry.UpdatedAt), ErrEntryNotFound)
	_, err = entries.Void(ctxB, a.entry.ID, a.entry.UpdatedAt)
	refused("voided A's entry", err, ErrEntryNotFound)
	_, err = attachments.Get(ctxB, a.entry.ID, a.attachment.ID)
	refused("read A's receipt", err, ErrAttachmentNotFound)
	_, err = attachments.Delete(ctxB, a.entry.ID, a.attachment.ID)
	refused("deleted A's receipt", err, ErrEntryNotFound)
	_, err = entries.GetPendingReconciliationByGig(ctxB, a.gig)
	refused("read A's pending decision", err, ErrReconciliationNotFound)
	_, err = entries.Create(ctxB, CreateEntryRequest{Kind: EntryKindExpense, AmountMinor: 1, Currency: "EUR", Category: "travel",
		EntryDate: "2026-10-03", Notes: "x", GigID: &a.gig})
	refused("created an entry on A's gig", err, ErrEntryValidation)

	documents, emails := NewDocumentRepository(testPool), NewEmailRepository(testPool)
	templates, agreements := NewAgreementTemplateRepository(testPool), NewAgreementInstanceRepository(testPool)
	_, err = documents.GetByID(ctxB, a.document.ID)
	refused("read A's document", err, ErrDocumentNotFound)
	if got, err := documents.ListByOwner(ctxB, DocumentOwnerInvoice, a.issued.ID); err != nil || len(got) != 0 {
		t.Errorf("B listed %d of A's documents, err = %v", len(got), err)
	}
	_, err = emails.GetByID(ctxB, a.email.ID)
	refused("read A's email", err, ErrEmailNotFound)
	_, err = emails.UpdateStatus(ctxB, a.email.ID, EmailStatusSent, "", nil)
	refused("marked A's email sent", err, ErrEmailNotFound)
	if got, err := emails.ClaimFailedForRetry(ctxB, 10, 5, 1); err != nil || len(got) != 1 || got[0].ID != b.email.ID {
		t.Errorf("B claimed %d emails to send, want only their own, err = %v", len(got), err)
	}
	_, err = templates.GetByID(ctxB, a.template.ID)
	refused("read A's agreement template", err, ErrAgreementTemplateNotFound)
	if got, err := templates.GetLatestByName(ctxB, a.template.Name); err != nil || got.ID != b.template.ID {
		t.Errorf("B got template %+v for a name both DJs use, err = %v", got, err)
	}
	_, err = agreements.GetByID(ctxB, a.agreement.ID)
	refused("read A's agreement", err, ErrAgreementInstanceNotFound)
	_, err = agreements.Sign(ctxB, a.agreement.ID, SignAgreementRequest{SignerRole: "dj", SignedBy: "B", UpdatedAt: a.agreement.UpdatedAt})
	refused("signed A's agreement", err, ErrAgreementInstanceNotFound)

	// owner_id is not a foreign key, so B can store a document under the id of
	// A's invoice. That must not replace A's document or block A's next one.
	req := CreateDocumentRequest{OwnerType: DocumentOwnerInvoice, OwnerID: a.issued.ID, Kind: DocumentKindInvoicePDF, Filename: "b.pdf", MimeType: "application/pdf"}
	if d, err := documents.CreateWithDetails(ctxB, req, CreateDocumentDetails{StorageKey: "isolation/b", SizeBytes: 1, ChecksumSHA256: "b"}); err != nil || d.Version != 1 {
		t.Errorf("B's document = %+v, err = %v", d, err)
	}
	if d, err := documents.GetCurrentByKind(ctxA, DocumentOwnerInvoice, a.issued.ID, DocumentKindInvoicePDF); err != nil || d.ID != a.document.ID {
		t.Errorf("A's current document = %+v, err = %v", d, err)
	}

	// Every table, below the repositories: A's rows are hidden from B, and B
	// cannot hand a row to A.
	for _, table := range financeTables {
		var own, foreign int
		if err := testPool.QueryRow(ctxB, `SELECT count(*) FILTER (WHERE tenant_id = $1), count(*) FILTER (WHERE tenant_id <> $1) FROM `+table,
			b.tenant).Scan(&own, &foreign); err != nil || own == 0 || foreign != 0 {
			t.Errorf("%s: B sees %d own and %d foreign rows, err = %v", table, own, foreign, err)
		}
		if table == "documents" {
			continue // cannot be updated at all, see below
		}
		_, err := testPool.Exec(ctxB, `UPDATE `+table+` SET tenant_id = $1`, a.tenant)
		wantPgError(t, table+": B gave a row to A", err, "42501", "")
	}

	const insertDocument = `INSERT INTO documents (tenant_id, owner_type, owner_id, storage_key, filename, mime_type, size_bytes, checksum_sha256)
		VALUES ($1, 'other', $2, 'k', 'f', 'm', 1, 'x')`
	_, err = testPool.Exec(ctxB, insertDocument, a.tenant, uuid.New())
	wantPgError(t, "documents: B stored a row for A", err, "42501", "")
	// Not even the table's owner can move a document to another tenant.
	_, err = testDB.Exec(`UPDATE documents SET tenant_id = $1 WHERE id = $2`, b.tenant, a.document.ID)
	wantPgError(t, "documents: moved to another tenant", err, "P0001", "")

	if inv, _, err := invoices.GetByID(ctxA, a.issued.ID); err != nil || inv.Status != InvoiceStatusIssued || !inv.UpdatedAt.Equal(a.issued.UpdatedAt) {
		t.Errorf("A's invoice changed: %+v, err = %v", inv, err)
	}
	if e, err := entries.Get(ctxA, a.entry.ID); err != nil || !e.UpdatedAt.Equal(a.entry.UpdatedAt) {
		t.Errorf("A's entry changed: %+v, err = %v", e, err)
	}
}

// Foreign key checks bypass row level security, so each key must include the
// tenant: DJ B's rows cannot point at DJ A's.
func TestIntegration_FinanceRowsCannotPointAtAnotherTenant(t *testing.T) {
	requirePG(t)
	ctxA, a := seedFinanceBooks(t, "DJ A")
	ctxB, b := seedFinanceBooks(t, "DJ B")
	for _, link := range []struct {
		constraint, table, column string
		row, target               uuid.UUID
	}{
		{"invoices_gig_id_fkey", "invoices", "gig_id", b.issued.ID, a.gig},
		{"invoices_customer_contact_id_fkey", "invoices", "customer_contact_id", b.issued.ID, a.contact},
		{"invoices_credits_invoice_id_fkey", "invoices", "credits_invoice_id", b.corrected.CreditNote.ID, a.issued.ID},
		{"invoices_replaced_by_invoice_id_fkey", "invoices", "replaced_by_invoice_id", b.corrected.Original.ID, a.issued.ID},
		{"invoice_lines_invoice_id_fkey", "invoice_lines", "invoice_id", uuid.Nil, a.issued.ID},
		{"payments_invoice_id_fkey", "payments", "invoice_id", b.payment.ID, a.issued.ID},
		{"finance_entries_gig_id_fkey", "finance_entries", "gig_id", b.entry.ID, a.gig},
		{"finance_entry_attachments_entry_id_fkey", "finance_entry_attachments", "entry_id", b.attachment.ID, a.entry.ID},
		{"finance_entry_reconciliations_entry_id_fkey", "finance_entry_reconciliations", "entry_id", b.recon, a.entry.ID},
		{"agreement_instances_template_id_fkey", "agreement_instances", "template_id", b.agreement.ID, a.template.ID},
		{"agreement_instances_document_id_fkey", "agreement_instances", "document_id", b.agreement.ID, a.document.ID},
	} {
		_, err := testPool.Exec(ctxB, `UPDATE `+link.table+` SET `+link.column+` = $1 WHERE id = $2 OR $2 = '00000000-0000-0000-0000-000000000000'`,
			link.target, link.row)
		wantPgError(t, link.constraint, err, "23503", link.constraint)
	}
	// One pending decision per gig is unique, so this one needs a gig of A's without one.
	var freeGig uuid.UUID
	if err := testPool.QueryRow(ctxA, `INSERT INTO gigs (date) VALUES (now()) RETURNING id`).Scan(&freeGig); err != nil {
		t.Fatal(err)
	}
	_, err := testPool.Exec(ctxB, `UPDATE finance_entry_reconciliations SET gig_id = $1 WHERE id = $2`, freeGig, b.recon)
	wantPgError(t, "reconciliation gig", err, "23503", "finance_entry_reconciliations_gig_id_fkey")

	// Deleting a customer clears the link and leaves the invoice with its owner.
	if _, err := testPool.Exec(ctxA, `DELETE FROM contacts WHERE id = $1`, a.contact); err != nil {
		t.Fatal(err)
	}
	var linked int
	if err := testPool.QueryRow(ctxA, `SELECT count(customer_contact_id) FROM invoices WHERE id = $1`, a.issued.ID).Scan(&linked); err != nil || linked != 0 {
		t.Errorf("invoice still has %d customer links, err = %v", linked, err)
	}
	if _, _, err := newTestInvoiceService().GetByID(ctxA, a.issued.ID); err != nil {
		t.Errorf("A lost the invoice of a deleted customer: %v", err)
	}
}

func wantPgError(t *testing.T, what string, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Errorf("%s: err = %v, want %s %s", what, err, code, constraint)
	}
}
