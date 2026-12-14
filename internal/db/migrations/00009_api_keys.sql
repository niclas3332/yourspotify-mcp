-- +goose Up

-- API keys for other programs (e.g. a music downloader) that read the
-- playlist backups through /api/ext/v1. Only the keyed hash is stored.
CREATE TABLE api_keys (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text NOT NULL,
    prefix       text NOT NULL,              -- first characters of the key, shown in the UI
    token_hash   text NOT NULL UNIQUE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    revoked_at   timestamptz
);
CREATE INDEX api_keys_user ON api_keys (user_id, created_at DESC);

-- ISRC of backed up tracks (from Spotify's external_ids).
ALTER TABLE backup_tracks ADD COLUMN isrc text;

-- Load every backed up playlist once more on the next run, so that the
-- ISRC of all stored tracks is filled in. No new versions are created when
-- the tracks did not change.
UPDATE playlist_backups SET snapshot_id = '';

-- +goose Down
ALTER TABLE backup_tracks DROP COLUMN isrc;
DROP TABLE api_keys;
