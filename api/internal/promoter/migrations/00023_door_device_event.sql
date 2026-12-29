-- +goose Up
-- A phone set up with a code works for that code's event only, and until a few
-- hours after it ends. NULL: a browser registered by a signed-in member, which
-- may open any event, or a phone paired before this column existed.
ALTER TABLE door_devices ADD COLUMN event_id UUID REFERENCES events (id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE door_devices DROP COLUMN IF EXISTS event_id;
