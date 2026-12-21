-- +goose Up

-- Outreach belongs to a tenant (ADR 0008). Constraints and indexes keep their
-- names. Rolling back to a version that still says ON CONFLICT (email) makes
-- adding a suppression fail, so a release that no longer does must come first.
ALTER TABLE outreach_availability_slots ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE outreach_templates          ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE outreach_suppressions       ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE outreach_requests           ADD COLUMN tenant_id UUID;

UPDATE outreach_availability_slots SET tenant_id = (SELECT id FROM tenants);
UPDATE outreach_templates          SET tenant_id = (SELECT id FROM tenants);
UPDATE outreach_suppressions       SET tenant_id = (SELECT id FROM tenants);
UPDATE outreach_requests           SET tenant_id = (SELECT id FROM tenants);

ALTER TABLE outreach_availability_slots ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT outreach_availability_slots_tenant_id_id_key UNIQUE (tenant_id, id),
    DROP CONSTRAINT outreach_availability_slots_date_city_country_key,
    ADD CONSTRAINT outreach_availability_slots_date_city_country_key UNIQUE (tenant_id, date, city, country);
ALTER TABLE outreach_templates          ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT outreach_templates_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE outreach_suppressions       ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    DROP CONSTRAINT outreach_suppressions_email_key,
    ADD CONSTRAINT outreach_suppressions_email_key UNIQUE (tenant_id, email);
ALTER TABLE outreach_requests           ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;

DROP INDEX outreach_templates_one_default;
CREATE UNIQUE INDEX outreach_templates_one_default ON outreach_templates (tenant_id, direction) WHERE is_default AND deleted_at IS NULL;
DROP INDEX outreach_templates_name;
CREATE UNIQUE INDEX outreach_templates_name ON outreach_templates (tenant_id, lower(name)) WHERE deleted_at IS NULL;

-- A request can only point at its own tenant's rows. epk_exports follows when
-- that table gets its tenant.
ALTER TABLE email_messages ADD CONSTRAINT email_messages_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE outreach_requests
    DROP CONSTRAINT outreach_requests_contact_id_fkey,
    DROP CONSTRAINT outreach_requests_availability_slot_id_fkey,
    DROP CONSTRAINT outreach_requests_template_id_fkey,
    DROP CONSTRAINT outreach_requests_email_message_id_fkey,
    ADD CONSTRAINT outreach_requests_contact_id_fkey FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id),
    ADD CONSTRAINT outreach_requests_availability_slot_id_fkey FOREIGN KEY (tenant_id, availability_slot_id) REFERENCES outreach_availability_slots (tenant_id, id) ON DELETE SET NULL (availability_slot_id),
    ADD CONSTRAINT outreach_requests_template_id_fkey FOREIGN KEY (tenant_id, template_id) REFERENCES outreach_templates (tenant_id, id) ON DELETE SET NULL (template_id),
    ADD CONSTRAINT outreach_requests_email_message_id_fkey FOREIGN KEY (tenant_id, email_message_id) REFERENCES email_messages (tenant_id, id) ON DELETE SET NULL (email_message_id);

ALTER TABLE outreach_availability_slots ENABLE ROW LEVEL SECURITY;
ALTER TABLE outreach_templates          ENABLE ROW LEVEL SECURITY;
ALTER TABLE outreach_suppressions       ENABLE ROW LEVEL SECURITY;
ALTER TABLE outreach_requests           ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON outreach_availability_slots
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON outreach_templates
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON outreach_suppressions
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON outreach_requests
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY tenant_isolation ON outreach_requests;
DROP POLICY tenant_isolation ON outreach_suppressions;
DROP POLICY tenant_isolation ON outreach_templates;
DROP POLICY tenant_isolation ON outreach_availability_slots;
ALTER TABLE outreach_requests           DISABLE ROW LEVEL SECURITY;
ALTER TABLE outreach_suppressions       DISABLE ROW LEVEL SECURITY;
ALTER TABLE outreach_templates          DISABLE ROW LEVEL SECURITY;
ALTER TABLE outreach_availability_slots DISABLE ROW LEVEL SECURITY;
-- Dropping tenant_id also drops the keys and indexes that use it.
ALTER TABLE outreach_requests DROP COLUMN tenant_id;
ALTER TABLE outreach_suppressions DROP COLUMN tenant_id,
    ADD CONSTRAINT outreach_suppressions_email_key UNIQUE (email);
ALTER TABLE outreach_templates DROP COLUMN tenant_id;
ALTER TABLE outreach_availability_slots DROP COLUMN tenant_id,
    ADD CONSTRAINT outreach_availability_slots_date_city_country_key UNIQUE (date, city, country);
ALTER TABLE email_messages DROP CONSTRAINT email_messages_tenant_id_id_key;
CREATE UNIQUE INDEX outreach_templates_one_default ON outreach_templates (direction) WHERE is_default AND deleted_at IS NULL;
CREATE UNIQUE INDEX outreach_templates_name ON outreach_templates (lower(name)) WHERE deleted_at IS NULL;
ALTER TABLE outreach_requests
    ADD CONSTRAINT outreach_requests_contact_id_fkey FOREIGN KEY (contact_id) REFERENCES contacts(id),
    ADD CONSTRAINT outreach_requests_availability_slot_id_fkey FOREIGN KEY (availability_slot_id) REFERENCES outreach_availability_slots(id) ON DELETE SET NULL,
    ADD CONSTRAINT outreach_requests_template_id_fkey FOREIGN KEY (template_id) REFERENCES outreach_templates(id) ON DELETE SET NULL,
    ADD CONSTRAINT outreach_requests_email_message_id_fkey FOREIGN KEY (email_message_id) REFERENCES email_messages(id) ON DELETE SET NULL;
