-- +goose Up
-- Secret of the calendar feed link. Empty until the DJ first asks for a new
-- link; until then the feed accepts ICAL_SECRET.
ALTER TABLE user_settings ADD COLUMN calendar_token TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE user_settings DROP COLUMN calendar_token;
