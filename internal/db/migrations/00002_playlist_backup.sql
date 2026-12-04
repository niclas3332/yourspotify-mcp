-- +goose Up

-- Playlists (and the "Liked Songs", playlist_id = 'liked') whose state is
-- backed up. Spotify has no webhooks: the server polls and compares
-- snapshot_id (liked songs: total + first page, see internal/playlists).
CREATE TABLE playlist_backups (
    user_id         text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    playlist_id     text NOT NULL,
    name            text NOT NULL DEFAULT '',
    description     text NOT NULL DEFAULT '',
    image           text,
    owner_id        text NOT NULL DEFAULT '',
    owner_name      text NOT NULL DEFAULT '',
    collaborative   boolean NOT NULL DEFAULT false,
    readable        boolean NOT NULL DEFAULT true,  -- false: items not readable (playlist of someone else)
    track_count     integer NOT NULL DEFAULT 0,
    snapshot_id     text NOT NULL DEFAULT '',       -- of the newest version
    last_checked_at timestamptz,
    deleted_at      timestamptz,                    -- no longer in the user's library
    PRIMARY KEY (user_id, playlist_id)
);

-- One row per saved state. items = [{"id": "<track id>", "added_at": "..."}] in playlist order.
CREATE TABLE playlist_versions (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     text NOT NULL,
    playlist_id text NOT NULL,
    snapshot_id text NOT NULL DEFAULT '',
    name        text NOT NULL DEFAULT '',
    taken_at    timestamptz NOT NULL DEFAULT now(),
    track_count integer NOT NULL,
    duration_ms bigint NOT NULL DEFAULT 0,
    added       integer NOT NULL DEFAULT 0,
    removed     integer NOT NULL DEFAULT 0,
    first       boolean NOT NULL DEFAULT false,
    items       jsonb NOT NULL,
    FOREIGN KEY (user_id, playlist_id) REFERENCES playlist_backups (user_id, playlist_id) ON DELETE CASCADE
);
CREATE INDEX playlist_versions_playlist ON playlist_versions (user_id, playlist_id, taken_at DESC);

-- Track data for backups and cleanup, taken from the playlist item objects
-- (no extra API calls, independent of the statistics catalog).
CREATE TABLE backup_tracks (
    id          text PRIMARY KEY,
    uri         text NOT NULL DEFAULT '',
    name        text NOT NULL DEFAULT '',
    artists     jsonb NOT NULL DEFAULT '[]'::jsonb,  -- [{"id","name"}]
    album       jsonb NOT NULL DEFAULT '{}'::jsonb,  -- {"id","name","image"}
    duration_ms integer NOT NULL DEFAULT 0,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- Cleanup actions (tracks moved from a source to an archive playlist), for undo.
-- items = [{"id", "position", "added_at"}]
CREATE TABLE cleanup_actions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source_id    text NOT NULL,
    source_name  text NOT NULL DEFAULT '',
    archive_id   text,
    archive_name text,
    items        jsonb NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    undone_at    timestamptz
);
CREATE INDEX cleanup_actions_user ON cleanup_actions (user_id, created_at DESC);

CREATE INDEX playback_events_user_context ON playback_events (user_id, context_uri, track_id);

-- +goose Down
DROP INDEX playback_events_user_context;
DROP TABLE cleanup_actions, backup_tracks, playlist_versions, playlist_backups;
