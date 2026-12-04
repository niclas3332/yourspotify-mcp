-- +goose Up

-- Where a play started from (recently-played "context"): playlist, collection
-- (= liked songs), album, artist, ...; NULL = unknown (plays from before this
-- column, imports, or plays Spotify reports without context).
ALTER TABLE plays ADD COLUMN context_type text, ADD COLUMN context_uri text;
CREATE INDEX plays_user_context ON plays (user_id, context_uri) WHERE context_uri IS NOT NULL;

-- Every recently-played item exactly as Spotify sent it, also the ones that
-- did not become a play (duplicates, tracks without artist).
CREATE TABLE recent_plays_raw (
    user_id       text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    played_at     timestamptz NOT NULL,
    track_id      text NOT NULL,
    context_type  text,
    context_uri   text,
    item          jsonb NOT NULL,
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, played_at, track_id)
);

-- Skip tracker: everything the player state tells.
ALTER TABLE playback_events
    ADD COLUMN item_type       text NOT NULL DEFAULT 'track', -- track, episode
    ADD COLUMN context_type    text,
    ADD COLUMN device_id       text,
    ADD COLUMN device_type     text,
    ADD COLUMN volume_percent  integer,
    ADD COLUMN repeat_state    text,
    ADD COLUMN private_session boolean,
    -- estimated from the previous playback: trackdone (previous ran to the
    -- end), after_skip (previous was skipped), context_change (other
    -- playlist/album or a gap: started on purpose), restart, first (first
    -- playback seen after a pause of 30+ min or a server start)
    ADD COLUMN start_reason    text,
    ADD COLUMN paused_ms       integer NOT NULL DEFAULT 0, -- time seen paused
    ADD COLUMN polls           integer NOT NULL DEFAULT 0,
    ADD COLUMN state_start     jsonb,                      -- raw player state, first poll
    ADD COLUMN state_end       jsonb;                      -- raw player state, last poll
CREATE INDEX playback_events_user_type ON playback_events (user_id, item_type, started_at);

-- Spotify data exports, every entry with all fields (also < 30 s, podcasts,
-- audiobooks). plays keeps only the tracks >= 30 s, as your_spotify did.
CREATE TABLE streaming_history (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id           text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    format            text NOT NULL,            -- full-privacy | privacy
    ts                timestamptz NOT NULL,     -- end of the stream
    ms_played         integer NOT NULL,
    item_type         text NOT NULL,            -- track, episode, audiobook, video, unknown
    track_id          text,                     -- full-privacy: from the URI; privacy: from the search match
    uri               text,
    track_name        text,
    artist_name       text,
    album_name        text,
    episode_name      text,
    show_name         text,
    platform          text,
    conn_country      text,
    ip_addr           text,
    reason_start      text,
    reason_end        text,
    shuffle           boolean,
    skipped           boolean,
    offline           boolean,
    offline_timestamp bigint,
    incognito_mode    boolean,
    raw               jsonb NOT NULL,
    import_id         text
);
CREATE UNIQUE INDEX streaming_history_dedup ON streaming_history
    (user_id, format, ts, ms_played, coalesce(uri, ''), coalesce(track_name, ''), coalesce(episode_name, ''));
CREATE INDEX streaming_history_user_track ON streaming_history (user_id, track_id);
CREATE INDEX streaming_history_user_ts ON streaming_history (user_id, ts);

-- Playlist backups: metadata per version (description, public, collaborative,
-- image, owner); a new version is also written when only these change.
ALTER TABLE playlist_versions ADD COLUMN meta jsonb NOT NULL DEFAULT '{}'::jsonb;

-- Names of playback contexts that are not in playlist_backups (playlists
-- of others the user does not follow), fetched from Spotify on demand.
CREATE TABLE context_names (
    uri        text PRIMARY KEY,
    name       text,
    image      text,
    owner_name text,
    status     integer NOT NULL DEFAULT 200, -- HTTP status of the last fetch (404: not available)
    fetched_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE context_names;
ALTER TABLE playlist_versions DROP COLUMN meta;
DROP TABLE streaming_history;
DROP INDEX playback_events_user_type;
ALTER TABLE playback_events
    DROP COLUMN item_type, DROP COLUMN context_type, DROP COLUMN device_id, DROP COLUMN device_type,
    DROP COLUMN volume_percent, DROP COLUMN repeat_state, DROP COLUMN private_session, DROP COLUMN start_reason,
    DROP COLUMN paused_ms, DROP COLUMN polls, DROP COLUMN state_start, DROP COLUMN state_end;
DROP TABLE recent_plays_raw;
DROP INDEX plays_user_context;
ALTER TABLE plays DROP COLUMN context_type, DROP COLUMN context_uri;
