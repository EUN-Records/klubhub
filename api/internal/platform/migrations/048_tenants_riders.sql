-- +goose Up

-- Rider templates and gig riders belong to a tenant (ADR 0008). Constraints
-- and indexes keep their names; the repository matches some of them.
-- rider_attachments_one_per_gig needs no tenant: a gig already belongs to one.
ALTER TABLE rider_templates   ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE rider_attachments ADD COLUMN tenant_id UUID;

UPDATE rider_templates   SET tenant_id = (SELECT id FROM tenants);
UPDATE rider_attachments SET tenant_id = (SELECT id FROM tenants);

ALTER TABLE rider_templates   ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT rider_templates_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE rider_attachments ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;

DROP INDEX rider_templates_name_unique;
CREATE UNIQUE INDEX rider_templates_name_unique ON rider_templates (tenant_id, lower(name)) WHERE deleted_at IS NULL;

-- A gig rider can only point at a gig and a template of its own tenant.
ALTER TABLE rider_attachments
    DROP CONSTRAINT rider_attachments_gig_id_fkey,
    DROP CONSTRAINT rider_attachments_template_id_fkey,
    ADD CONSTRAINT rider_attachments_gig_id_fkey FOREIGN KEY (tenant_id, gig_id) REFERENCES gigs (tenant_id, id) ON DELETE RESTRICT,
    ADD CONSTRAINT rider_attachments_template_id_fkey FOREIGN KEY (tenant_id, template_id) REFERENCES rider_templates (tenant_id, id) ON DELETE SET NULL (template_id);

ALTER TABLE rider_templates   ENABLE ROW LEVEL SECURITY;
ALTER TABLE rider_attachments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON rider_templates
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON rider_attachments
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY tenant_isolation ON rider_attachments;
DROP POLICY tenant_isolation ON rider_templates;
ALTER TABLE rider_attachments DISABLE ROW LEVEL SECURITY;
ALTER TABLE rider_templates   DISABLE ROW LEVEL SECURITY;
-- Dropping tenant_id also drops the keys and indexes that use it.
ALTER TABLE rider_attachments DROP COLUMN tenant_id;
ALTER TABLE rider_templates   DROP COLUMN tenant_id;
CREATE UNIQUE INDEX rider_templates_name_unique ON rider_templates (lower(name)) WHERE deleted_at IS NULL;
ALTER TABLE rider_attachments
    ADD CONSTRAINT rider_attachments_gig_id_fkey FOREIGN KEY (gig_id) REFERENCES gigs (id) ON DELETE RESTRICT,
    ADD CONSTRAINT rider_attachments_template_id_fkey FOREIGN KEY (template_id) REFERENCES rider_templates (id) ON DELETE SET NULL;
