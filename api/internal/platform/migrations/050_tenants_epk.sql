-- +goose Up

-- The press kit and its PDF exports belong to a tenant (ADR 0008).
ALTER TABLE epk_content ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE epk_exports ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;

UPDATE epk_content SET tenant_id = (SELECT id FROM tenants);
UPDATE epk_exports SET tenant_id = (SELECT id FROM tenants);

ALTER TABLE epk_content ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
ALTER TABLE epk_exports ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT epk_exports_tenant_id_id_key UNIQUE (tenant_id, id);

-- One press kit per tenant.
DROP INDEX epk_content_singleton;
CREATE UNIQUE INDEX epk_content_singleton ON epk_content (tenant_id);

-- An outreach request can only attach an export of its own tenant.
ALTER TABLE outreach_requests
    DROP CONSTRAINT outreach_requests_epk_export_id_fkey,
    ADD CONSTRAINT outreach_requests_epk_export_id_fkey FOREIGN KEY (tenant_id, epk_export_id) REFERENCES epk_exports (tenant_id, id) ON DELETE SET NULL (epk_export_id);

ALTER TABLE epk_content ENABLE ROW LEVEL SECURITY;
ALTER TABLE epk_exports ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON epk_content
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON epk_exports
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY tenant_isolation ON epk_exports;
DROP POLICY tenant_isolation ON epk_content;
ALTER TABLE epk_exports DISABLE ROW LEVEL SECURITY;
ALTER TABLE epk_content DISABLE ROW LEVEL SECURITY;
ALTER TABLE outreach_requests DROP CONSTRAINT outreach_requests_epk_export_id_fkey;
-- Dropping tenant_id also drops the keys and indexes that use it.
ALTER TABLE epk_exports DROP COLUMN tenant_id;
ALTER TABLE epk_content DROP COLUMN tenant_id;
CREATE UNIQUE INDEX epk_content_singleton ON epk_content ((true));
ALTER TABLE outreach_requests
    ADD CONSTRAINT outreach_requests_epk_export_id_fkey FOREIGN KEY (epk_export_id) REFERENCES epk_exports (id) ON DELETE SET NULL;
