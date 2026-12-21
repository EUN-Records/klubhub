-- +goose Up

-- Tenants (ADR 0008): one DJ is one tenant. A self-hosted install has exactly
-- one, created here, and owns every existing row.
CREATE TABLE tenants (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO tenants (name) VALUES ('Default');

ALTER TABLE gigs           ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE gig_venues     ADD COLUMN tenant_id UUID;
ALTER TABLE gig_contacts   ADD COLUMN tenant_id UUID;
ALTER TABLE tracklist_gigs ADD COLUMN tenant_id UUID;

UPDATE gigs           SET tenant_id = (SELECT id FROM tenants);
UPDATE gig_venues     SET tenant_id = (SELECT id FROM tenants);
UPDATE gig_contacts   SET tenant_id = (SELECT id FROM tenants);
UPDATE tracklist_gigs SET tenant_id = (SELECT id FROM tenants);

-- The default fills tenant_id from the connection, so INSERTs do not name it.
-- Without a tenant the setting is missing or '' and the cast raises.
ALTER TABLE gigs           ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
ALTER TABLE gig_venues     ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
ALTER TABLE gig_contacts   ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
ALTER TABLE tracklist_gigs ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;

-- Foreign key checks bypass row level security, so links carry the tenant too:
-- a link can only point at a gig of its own tenant.
ALTER TABLE gigs ADD CONSTRAINT gigs_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE gig_venues
    DROP CONSTRAINT gig_venues_gig_id_fkey,
    ADD CONSTRAINT gig_venues_gig_fkey FOREIGN KEY (tenant_id, gig_id) REFERENCES gigs (tenant_id, id) ON DELETE CASCADE;
ALTER TABLE gig_contacts
    DROP CONSTRAINT gig_contacts_gig_id_fkey,
    ADD CONSTRAINT gig_contacts_gig_fkey FOREIGN KEY (tenant_id, gig_id) REFERENCES gigs (tenant_id, id) ON DELETE CASCADE;
ALTER TABLE tracklist_gigs
    DROP CONSTRAINT tracklist_gigs_gig_id_fkey,
    ADD CONSTRAINT tracklist_gigs_gig_fkey FOREIGN KEY (tenant_id, gig_id) REFERENCES gigs (tenant_id, id) ON DELETE CASCADE;

-- No FORCE: the app never runs as the table owner (app_role.sql), and FORCE
-- would make pg_dump fail for an owner that is not a superuser.
ALTER TABLE gigs           ENABLE ROW LEVEL SECURITY;
ALTER TABLE gig_venues     ENABLE ROW LEVEL SECURITY;
ALTER TABLE gig_contacts   ENABLE ROW LEVEL SECURITY;
ALTER TABLE tracklist_gigs ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON gigs
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON gig_venues
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON gig_contacts
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON tracklist_gigs
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY tenant_isolation ON tracklist_gigs;
DROP POLICY tenant_isolation ON gig_contacts;
DROP POLICY tenant_isolation ON gig_venues;
DROP POLICY tenant_isolation ON gigs;
ALTER TABLE tracklist_gigs DISABLE ROW LEVEL SECURITY;
ALTER TABLE gig_contacts   DISABLE ROW LEVEL SECURITY;
ALTER TABLE gig_venues     DISABLE ROW LEVEL SECURITY;
ALTER TABLE gigs           DISABLE ROW LEVEL SECURITY;
-- Dropping tenant_id also drops the composite keys that use it.
ALTER TABLE tracklist_gigs DROP COLUMN tenant_id, ADD CONSTRAINT tracklist_gigs_gig_id_fkey FOREIGN KEY (gig_id) REFERENCES gigs(id) ON DELETE CASCADE;
ALTER TABLE gig_contacts   DROP COLUMN tenant_id, ADD CONSTRAINT gig_contacts_gig_id_fkey FOREIGN KEY (gig_id) REFERENCES gigs(id) ON DELETE CASCADE;
ALTER TABLE gig_venues     DROP COLUMN tenant_id, ADD CONSTRAINT gig_venues_gig_id_fkey FOREIGN KEY (gig_id) REFERENCES gigs(id) ON DELETE CASCADE;
ALTER TABLE gigs           DROP COLUMN tenant_id;
DROP TABLE tenants;
