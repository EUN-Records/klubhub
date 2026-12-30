-- +goose Up

-- Tracklists and their tracks belong to a tenant (ADR 0008). Constraints keep
-- their names. tracks_tracklist_position_key needs no tenant: a tracklist
-- already belongs to one.
ALTER TABLE tracklists ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE tracks     ADD COLUMN tenant_id UUID;

UPDATE tracklists SET tenant_id = (SELECT id FROM tenants);
UPDATE tracks     SET tenant_id = (SELECT id FROM tenants);

ALTER TABLE tracklists ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT tracklists_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE tracks     ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;

-- A track or a gig link can only point at a tracklist of its own tenant.
ALTER TABLE tracks
    DROP CONSTRAINT tracks_tracklist_id_fkey,
    ADD CONSTRAINT tracks_tracklist_id_fkey FOREIGN KEY (tenant_id, tracklist_id) REFERENCES tracklists (tenant_id, id);
ALTER TABLE tracklist_gigs
    DROP CONSTRAINT tracklist_gigs_tracklist_id_fkey,
    ADD CONSTRAINT tracklist_gigs_tracklist_id_fkey FOREIGN KEY (tenant_id, tracklist_id) REFERENCES tracklists (tenant_id, id) ON DELETE CASCADE;

ALTER TABLE tracklists ENABLE ROW LEVEL SECURITY;
ALTER TABLE tracks     ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tracklists
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON tracks
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY tenant_isolation ON tracks;
DROP POLICY tenant_isolation ON tracklists;
ALTER TABLE tracks     DISABLE ROW LEVEL SECURITY;
ALTER TABLE tracklists DISABLE ROW LEVEL SECURITY;
ALTER TABLE tracklist_gigs
    DROP CONSTRAINT tracklist_gigs_tracklist_id_fkey,
    ADD CONSTRAINT tracklist_gigs_tracklist_id_fkey FOREIGN KEY (tracklist_id) REFERENCES tracklists(id) ON DELETE CASCADE;
-- Dropping tenant_id also drops the keys that use it.
ALTER TABLE tracks     DROP COLUMN tenant_id, ADD CONSTRAINT tracks_tracklist_id_fkey FOREIGN KEY (tracklist_id) REFERENCES tracklists(id);
ALTER TABLE tracklists DROP COLUMN tenant_id;
