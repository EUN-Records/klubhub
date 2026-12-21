-- +goose Up

-- Stored documents, sent emails and agreements belong to a tenant (ADR 0008).
-- Constraints and indexes keep their names.
ALTER TABLE documents           ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE email_messages      ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE agreement_templates ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE agreement_instances ADD COLUMN tenant_id UUID;

-- documents_immutable allows this update: it does not know tenant_id yet.
UPDATE documents           SET tenant_id = (SELECT id FROM tenants);
UPDATE email_messages      SET tenant_id = (SELECT id FROM tenants);
UPDATE agreement_templates SET tenant_id = (SELECT id FROM tenants);
UPDATE agreement_instances SET tenant_id = (SELECT id FROM tenants);

ALTER TABLE documents           ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT documents_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE email_messages      ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
ALTER TABLE agreement_templates ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT agreement_templates_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE agreement_instances ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;

-- From here on a document cannot move to another tenant either.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION documents_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'documents are immutable: rows cannot be deleted';
    END IF;
    IF NEW.id IS DISTINCT FROM OLD.id
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.owner_type IS DISTINCT FROM OLD.owner_type
        OR NEW.owner_id IS DISTINCT FROM OLD.owner_id
        OR NEW.kind IS DISTINCT FROM OLD.kind
        OR NEW.storage_key IS DISTINCT FROM OLD.storage_key
        OR NEW.filename IS DISTINCT FROM OLD.filename
        OR NEW.mime_type IS DISTINCT FROM OLD.mime_type
        OR NEW.size_bytes IS DISTINCT FROM OLD.size_bytes
        OR NEW.checksum_sha256 IS DISTINCT FROM OLD.checksum_sha256
        OR NEW.version IS DISTINCT FROM OLD.version
        OR NEW.uploaded_by IS DISTINCT FROM OLD.uploaded_by
        OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
        RAISE EXCEPTION 'documents are immutable: only is_current may change';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- owner_id is not a foreign key, so the indexes must not let one tenant's row
-- block another's. Template names are unique per tenant.
DROP INDEX documents_owner_kind_current_idx;
CREATE UNIQUE INDEX documents_owner_kind_current_idx ON documents (tenant_id, owner_type, owner_id, kind) WHERE is_current = true;
DROP INDEX documents_owner_kind_version_idx;
CREATE UNIQUE INDEX documents_owner_kind_version_idx ON documents (tenant_id, owner_type, owner_id, kind, version);
DROP INDEX agreement_templates_name_version_idx;
CREATE UNIQUE INDEX agreement_templates_name_version_idx ON agreement_templates (tenant_id, name, version);

-- An agreement can only use its own tenant's template and document.
ALTER TABLE agreement_instances
    DROP CONSTRAINT agreement_instances_template_id_fkey,
    DROP CONSTRAINT agreement_instances_document_id_fkey,
    ADD CONSTRAINT agreement_instances_template_id_fkey FOREIGN KEY (tenant_id, template_id) REFERENCES agreement_templates (tenant_id, id),
    ADD CONSTRAINT agreement_instances_document_id_fkey FOREIGN KEY (tenant_id, document_id) REFERENCES documents (tenant_id, id);

ALTER TABLE documents           ENABLE ROW LEVEL SECURITY;
ALTER TABLE email_messages      ENABLE ROW LEVEL SECURITY;
ALTER TABLE agreement_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE agreement_instances ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON documents
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON email_messages
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON agreement_templates
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON agreement_instances
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY tenant_isolation ON agreement_instances;
DROP POLICY tenant_isolation ON agreement_templates;
DROP POLICY tenant_isolation ON email_messages;
DROP POLICY tenant_isolation ON documents;
ALTER TABLE agreement_instances DISABLE ROW LEVEL SECURITY;
ALTER TABLE agreement_templates DISABLE ROW LEVEL SECURITY;
ALTER TABLE email_messages      DISABLE ROW LEVEL SECURITY;
ALTER TABLE documents           DISABLE ROW LEVEL SECURITY;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION documents_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'documents are immutable: rows cannot be deleted';
    END IF;
    IF NEW.id IS DISTINCT FROM OLD.id
        OR NEW.owner_type IS DISTINCT FROM OLD.owner_type
        OR NEW.owner_id IS DISTINCT FROM OLD.owner_id
        OR NEW.kind IS DISTINCT FROM OLD.kind
        OR NEW.storage_key IS DISTINCT FROM OLD.storage_key
        OR NEW.filename IS DISTINCT FROM OLD.filename
        OR NEW.mime_type IS DISTINCT FROM OLD.mime_type
        OR NEW.size_bytes IS DISTINCT FROM OLD.size_bytes
        OR NEW.checksum_sha256 IS DISTINCT FROM OLD.checksum_sha256
        OR NEW.version IS DISTINCT FROM OLD.version
        OR NEW.uploaded_by IS DISTINCT FROM OLD.uploaded_by
        OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
        RAISE EXCEPTION 'documents are immutable: only is_current may change';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
-- Dropping tenant_id also drops the keys and indexes that use it.
ALTER TABLE agreement_instances DROP COLUMN tenant_id,
    ADD CONSTRAINT agreement_instances_template_id_fkey FOREIGN KEY (template_id) REFERENCES agreement_templates(id),
    ADD CONSTRAINT agreement_instances_document_id_fkey FOREIGN KEY (document_id) REFERENCES documents(id);
ALTER TABLE agreement_templates DROP COLUMN tenant_id;
ALTER TABLE email_messages DROP COLUMN tenant_id;
ALTER TABLE documents DROP COLUMN tenant_id;
CREATE UNIQUE INDEX agreement_templates_name_version_idx ON agreement_templates (name, version);
CREATE UNIQUE INDEX documents_owner_kind_version_idx ON documents (owner_type, owner_id, kind, version);
CREATE UNIQUE INDEX documents_owner_kind_current_idx ON documents (owner_type, owner_id, kind) WHERE is_current = true;
