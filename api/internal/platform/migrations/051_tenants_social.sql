-- +goose Up

-- The Instagram account and its scheduled posts belong to a tenant (ADR 0008).
ALTER TABLE social_accounts ADD COLUMN tenant_id UUID REFERENCES tenants(id) ON DELETE RESTRICT;
ALTER TABLE scheduled_posts ADD COLUMN tenant_id UUID;

UPDATE social_accounts SET tenant_id = (SELECT id FROM tenants);
UPDATE scheduled_posts SET tenant_id = (SELECT id FROM tenants);

-- One account per platform and tenant.
ALTER TABLE social_accounts ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    ADD CONSTRAINT social_accounts_tenant_id_id_key UNIQUE (tenant_id, id),
    DROP CONSTRAINT social_accounts_platform_unique,
    ADD CONSTRAINT social_accounts_platform_unique UNIQUE (tenant_id, platform);

-- A post can only use an account of its own tenant.
ALTER TABLE scheduled_posts ALTER COLUMN tenant_id SET NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid,
    DROP CONSTRAINT scheduled_posts_account_id_fkey,
    ADD CONSTRAINT scheduled_posts_account_id_fkey FOREIGN KEY (tenant_id, account_id) REFERENCES social_accounts (tenant_id, id);

ALTER TABLE social_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE scheduled_posts ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON social_accounts
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON scheduled_posts
    USING (tenant_id = current_setting('app.tenant_id')::uuid) WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY tenant_isolation ON scheduled_posts;
DROP POLICY tenant_isolation ON social_accounts;
ALTER TABLE scheduled_posts DISABLE ROW LEVEL SECURITY;
ALTER TABLE social_accounts DISABLE ROW LEVEL SECURITY;
-- Dropping tenant_id also drops the keys that use it.
ALTER TABLE scheduled_posts DROP COLUMN tenant_id;
ALTER TABLE social_accounts DROP COLUMN tenant_id,
    ADD CONSTRAINT social_accounts_platform_unique UNIQUE (platform);
ALTER TABLE scheduled_posts
    ADD CONSTRAINT scheduled_posts_account_id_fkey FOREIGN KEY (account_id) REFERENCES social_accounts (id);
