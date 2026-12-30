-- +goose Up

-- Settings belong to a tenant (ADR 0008).
ALTER TABLE user_settings ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
UPDATE user_settings SET tenant_id = (SELECT id FROM tenants);
ALTER TABLE user_settings ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;

-- One live row per tenant. Nothing enforced that before, so two first requests
-- at once could create two rows. Keep the one saved last, hide the others.
UPDATE user_settings SET deleted_at = now()
WHERE deleted_at IS NULL AND id <> (
    SELECT id FROM user_settings WHERE deleted_at IS NULL ORDER BY updated_at DESC, created_at, id LIMIT 1);
CREATE UNIQUE INDEX user_settings_one_per_tenant ON user_settings (tenant_id) WHERE deleted_at IS NULL;

ALTER TABLE user_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON user_settings
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY tenant_isolation ON user_settings;
ALTER TABLE user_settings DISABLE ROW LEVEL SECURITY;
-- Dropping tenant_id also drops the index that uses it.
ALTER TABLE user_settings DROP COLUMN tenant_id;
