-- +goose Up

-- Contacts and venues belong to a tenant, like gigs in 041 (ADR 0008).
ALTER TABLE contacts ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE venues   ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
UPDATE contacts SET tenant_id = (SELECT id FROM tenants);
UPDATE venues   SET tenant_id = (SELECT id FROM tenants);
ALTER TABLE contacts
    ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT contacts_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE venues
    ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT venues_tenant_id_id_key UNIQUE (tenant_id, id);

-- A gig can only link to a contact or venue of its own tenant. Invoices and
-- outreach requests follow when those tables get their tenant.
ALTER TABLE gig_contacts
    DROP CONSTRAINT gig_contacts_contact_id_fkey,
    ADD CONSTRAINT gig_contacts_contact_fkey FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id) ON DELETE CASCADE;
ALTER TABLE gig_venues
    DROP CONSTRAINT gig_venues_venue_id_fkey,
    ADD CONSTRAINT gig_venues_venue_fkey FOREIGN KEY (tenant_id, venue_id) REFERENCES venues (tenant_id, id) ON DELETE CASCADE;

ALTER TABLE contacts ENABLE ROW LEVEL SECURITY;
ALTER TABLE venues   ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contacts
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON venues
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY tenant_isolation ON venues;
DROP POLICY tenant_isolation ON contacts;
ALTER TABLE venues   DISABLE ROW LEVEL SECURITY;
ALTER TABLE contacts DISABLE ROW LEVEL SECURITY;
ALTER TABLE gig_venues
    DROP CONSTRAINT gig_venues_venue_fkey,
    ADD CONSTRAINT gig_venues_venue_id_fkey FOREIGN KEY (venue_id) REFERENCES venues(id) ON DELETE CASCADE;
ALTER TABLE gig_contacts
    DROP CONSTRAINT gig_contacts_contact_fkey,
    ADD CONSTRAINT gig_contacts_contact_id_fkey FOREIGN KEY (contact_id) REFERENCES contacts(id) ON DELETE CASCADE;
ALTER TABLE venues   DROP COLUMN tenant_id;
ALTER TABLE contacts DROP COLUMN tenant_id;
