-- +goose Up
-- Wrong staff PIN tries per door device and event, so one phone cannot lock
-- the PIN for the others. door_pins.failed_attempts/locked_until now only
-- count for the manager PIN. A new staff PIN deletes the event's rows.
CREATE TABLE door_pin_tries (
    tenant_id        UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    event_id         UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    device_id        UUID NOT NULL REFERENCES door_devices (id) ON DELETE CASCADE,
    failed_attempts  INTEGER NOT NULL DEFAULT 0,
    locked_until     TIMESTAMPTZ,
    PRIMARY KEY (tenant_id, event_id, device_id)
);
ALTER TABLE door_pin_tries ENABLE ROW LEVEL SECURITY;
ALTER TABLE door_pin_tries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON door_pin_tries
    USING (tenant_id = current_setting('app.tenant_id')::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON door_pin_tries TO klubhub_app;
COMMENT ON TABLE door_pin_tries IS 'data_class: internal';

-- +goose Down
DROP TABLE IF EXISTS door_pin_tries;
