-- +goose Up

-- Random id of this installation (64 hex characters). Only used by the
-- optional telemetry (TELEMETRY=true) and created on its first send.
ALTER TABLE global_preferences ADD COLUMN install_id text;

-- +goose Down
ALTER TABLE global_preferences DROP COLUMN install_id;
