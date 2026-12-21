-- +goose Up

-- Invoices, payments, finance entries and the billing profile belong to a
-- tenant (ADR 0008). Constraints and indexes keep their names: the app
-- recognises some of them in errors, and so does the version before this one.
ALTER TABLE billing_profiles              ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE invoices                      ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE finance_entries               ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE invoice_lines                 ADD COLUMN tenant_id UUID;
ALTER TABLE payments                      ADD COLUMN tenant_id UUID;
ALTER TABLE finance_entry_attachments     ADD COLUMN tenant_id UUID;
ALTER TABLE finance_entry_reconciliations ADD COLUMN tenant_id UUID;

UPDATE billing_profiles              SET tenant_id = (SELECT id FROM tenants);
UPDATE invoices                      SET tenant_id = (SELECT id FROM tenants);
UPDATE finance_entries               SET tenant_id = (SELECT id FROM tenants);
UPDATE invoice_lines                 SET tenant_id = (SELECT id FROM tenants);
UPDATE payments                      SET tenant_id = (SELECT id FROM tenants);
UPDATE finance_entry_attachments     SET tenant_id = (SELECT id FROM tenants);
UPDATE finance_entry_reconciliations SET tenant_id = (SELECT id FROM tenants);

ALTER TABLE billing_profiles              ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
ALTER TABLE invoices                      ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT invoices_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE finance_entries               ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT finance_entries_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE invoice_lines                 ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
ALTER TABLE payments                      ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
ALTER TABLE finance_entry_attachments     ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
ALTER TABLE finance_entry_reconciliations ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;

-- One billing profile and one series of invoice numbers per tenant, not per install.
DROP INDEX billing_profiles_singleton_idx;
CREATE UNIQUE INDEX billing_profiles_singleton_idx ON billing_profiles (tenant_id);
DROP INDEX invoices_number_unique_idx;
CREATE UNIQUE INDEX invoices_number_unique_idx ON invoices (tenant_id, number_prefix, currency, number_seq);

-- Rows can only point at rows of their own tenant.
ALTER TABLE invoices
    DROP CONSTRAINT invoices_gig_id_fkey,
    DROP CONSTRAINT invoices_customer_contact_id_fkey,
    DROP CONSTRAINT invoices_credits_invoice_id_fkey,
    DROP CONSTRAINT invoices_replaced_by_invoice_id_fkey,
    ADD CONSTRAINT invoices_gig_id_fkey FOREIGN KEY (tenant_id, gig_id) REFERENCES gigs (tenant_id, id) ON DELETE RESTRICT,
    ADD CONSTRAINT invoices_customer_contact_id_fkey FOREIGN KEY (tenant_id, customer_contact_id) REFERENCES contacts (tenant_id, id) ON DELETE SET NULL (customer_contact_id),
    ADD CONSTRAINT invoices_credits_invoice_id_fkey FOREIGN KEY (tenant_id, credits_invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE RESTRICT,
    ADD CONSTRAINT invoices_replaced_by_invoice_id_fkey FOREIGN KEY (tenant_id, replaced_by_invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE RESTRICT;
ALTER TABLE invoice_lines
    DROP CONSTRAINT invoice_lines_invoice_id_fkey,
    ADD CONSTRAINT invoice_lines_invoice_id_fkey FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE CASCADE;
ALTER TABLE payments
    DROP CONSTRAINT payments_invoice_id_fkey,
    ADD CONSTRAINT payments_invoice_id_fkey FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoices (tenant_id, id) ON DELETE RESTRICT;
ALTER TABLE finance_entries
    DROP CONSTRAINT finance_entries_gig_id_fkey,
    ADD CONSTRAINT finance_entries_gig_id_fkey FOREIGN KEY (tenant_id, gig_id) REFERENCES gigs (tenant_id, id) ON DELETE RESTRICT;
ALTER TABLE finance_entry_attachments
    DROP CONSTRAINT finance_entry_attachments_entry_id_fkey,
    ADD CONSTRAINT finance_entry_attachments_entry_id_fkey FOREIGN KEY (tenant_id, entry_id) REFERENCES finance_entries (tenant_id, id) ON DELETE RESTRICT;
ALTER TABLE finance_entry_reconciliations
    DROP CONSTRAINT finance_entry_reconciliations_gig_id_fkey,
    DROP CONSTRAINT finance_entry_reconciliations_entry_id_fkey,
    ADD CONSTRAINT finance_entry_reconciliations_gig_id_fkey FOREIGN KEY (tenant_id, gig_id) REFERENCES gigs (tenant_id, id) ON DELETE RESTRICT,
    ADD CONSTRAINT finance_entry_reconciliations_entry_id_fkey FOREIGN KEY (tenant_id, entry_id) REFERENCES finance_entries (tenant_id, id) ON DELETE CASCADE;

ALTER TABLE billing_profiles              ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoices                      ENABLE ROW LEVEL SECURITY;
ALTER TABLE finance_entries               ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_lines                 ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments                      ENABLE ROW LEVEL SECURITY;
ALTER TABLE finance_entry_attachments     ENABLE ROW LEVEL SECURITY;
ALTER TABLE finance_entry_reconciliations ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON billing_profiles
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON invoices
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON finance_entries
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON invoice_lines
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON payments
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON finance_entry_attachments
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON finance_entry_reconciliations
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY tenant_isolation ON finance_entry_reconciliations;
DROP POLICY tenant_isolation ON finance_entry_attachments;
DROP POLICY tenant_isolation ON payments;
DROP POLICY tenant_isolation ON invoice_lines;
DROP POLICY tenant_isolation ON finance_entries;
DROP POLICY tenant_isolation ON invoices;
DROP POLICY tenant_isolation ON billing_profiles;
ALTER TABLE finance_entry_reconciliations DISABLE ROW LEVEL SECURITY;
ALTER TABLE finance_entry_attachments     DISABLE ROW LEVEL SECURITY;
ALTER TABLE payments                      DISABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_lines                 DISABLE ROW LEVEL SECURITY;
ALTER TABLE finance_entries               DISABLE ROW LEVEL SECURITY;
ALTER TABLE invoices                      DISABLE ROW LEVEL SECURITY;
ALTER TABLE billing_profiles              DISABLE ROW LEVEL SECURITY;
-- Dropping tenant_id also drops the keys and indexes that use it. Rows that
-- point at another table go first, then invoices and finance entries.
ALTER TABLE finance_entry_reconciliations DROP COLUMN tenant_id,
    ADD CONSTRAINT finance_entry_reconciliations_gig_id_fkey FOREIGN KEY (gig_id) REFERENCES gigs(id) ON DELETE RESTRICT,
    ADD CONSTRAINT finance_entry_reconciliations_entry_id_fkey FOREIGN KEY (entry_id) REFERENCES finance_entries(id) ON DELETE CASCADE;
ALTER TABLE finance_entry_attachments DROP COLUMN tenant_id,
    ADD CONSTRAINT finance_entry_attachments_entry_id_fkey FOREIGN KEY (entry_id) REFERENCES finance_entries(id) ON DELETE RESTRICT;
ALTER TABLE payments DROP COLUMN tenant_id,
    ADD CONSTRAINT payments_invoice_id_fkey FOREIGN KEY (invoice_id) REFERENCES invoices(id) ON DELETE RESTRICT;
ALTER TABLE invoice_lines DROP COLUMN tenant_id,
    ADD CONSTRAINT invoice_lines_invoice_id_fkey FOREIGN KEY (invoice_id) REFERENCES invoices(id) ON DELETE CASCADE;
ALTER TABLE finance_entries DROP COLUMN tenant_id,
    ADD CONSTRAINT finance_entries_gig_id_fkey FOREIGN KEY (gig_id) REFERENCES gigs(id) ON DELETE RESTRICT;
ALTER TABLE invoices
    DROP CONSTRAINT invoices_credits_invoice_id_fkey,
    DROP CONSTRAINT invoices_replaced_by_invoice_id_fkey;
ALTER TABLE invoices DROP COLUMN tenant_id,
    ADD CONSTRAINT invoices_gig_id_fkey FOREIGN KEY (gig_id) REFERENCES gigs(id) ON DELETE RESTRICT,
    ADD CONSTRAINT invoices_customer_contact_id_fkey FOREIGN KEY (customer_contact_id) REFERENCES contacts(id) ON DELETE SET NULL,
    ADD CONSTRAINT invoices_credits_invoice_id_fkey FOREIGN KEY (credits_invoice_id) REFERENCES invoices(id) ON DELETE RESTRICT,
    ADD CONSTRAINT invoices_replaced_by_invoice_id_fkey FOREIGN KEY (replaced_by_invoice_id) REFERENCES invoices(id) ON DELETE RESTRICT;
ALTER TABLE billing_profiles DROP COLUMN tenant_id;
CREATE UNIQUE INDEX invoices_number_unique_idx ON invoices (number_prefix, currency, number_seq);
CREATE UNIQUE INDEX billing_profiles_singleton_idx ON billing_profiles ((true));
