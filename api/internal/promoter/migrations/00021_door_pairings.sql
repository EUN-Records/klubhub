-- +goose Up
-- One-time codes that turn a phone into a door device without an admin login
-- on it. The row is deleted when the code is used; id becomes the device's id.
CREATE TABLE door_pairings (
    id          UUID PRIMARY KEY,
    tenant_id   UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    event_id    UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    label       TEXT NOT NULL CHECK (length(label) BETWEEN 1 AND 80),
    code_hash   BYTEA NOT NULL UNIQUE,
    created_by  UUID REFERENCES users (id) ON DELETE SET NULL,
    expires_at  TIMESTAMPTZ NOT NULL
);
ALTER TABLE door_pairings ENABLE ROW LEVEL SECURITY;
ALTER TABLE door_pairings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON door_pairings
    USING (tenant_id = current_setting('app.tenant_id')::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON door_pairings TO klubhub_app;
COMMENT ON TABLE door_pairings IS 'data_class: internal';

-- +goose Down
DROP TABLE IF EXISTS door_pairings;
