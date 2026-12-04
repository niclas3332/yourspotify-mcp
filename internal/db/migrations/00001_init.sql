-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Users. id = 24 hex characters (Mongo ObjectId of migrated users, random for
-- new ones), so ids stay the same as in your_spotify.
CREATE TABLE users (
    id                text PRIMARY KEY,
    spotify_id        text NOT NULL UNIQUE,
    username          text NOT NULL,
    admin             boolean NOT NULL DEFAULT false,
    settings          jsonb NOT NULL DEFAULT '{}'::jsonb,
    access_token      text,
    refresh_token     text,
    token_expires_at  timestamptz,
    scopes            text NOT NULL DEFAULT '',
    last_timestamp    timestamptz,
    first_listened_at timestamptz,
    public_token      text UNIQUE,
    created_at        timestamptz NOT NULL DEFAULT now()
);

-- Spotify metadata, shared by all users (as in your_spotify).
CREATE TABLE artists (
    id            text PRIMARY KEY,
    name          text NOT NULL DEFAULT '',
    genres        text[] NOT NULL DEFAULT '{}',
    images        jsonb NOT NULL DEFAULT '[]'::jsonb,
    popularity    integer,
    followers     integer,
    external_urls jsonb NOT NULL DEFAULT '{}'::jsonb,
    href          text NOT NULL DEFAULT '',
    uri           text NOT NULL DEFAULT ''
);
CREATE INDEX artists_name_trgm ON artists USING gin (name gin_trgm_ops);

CREATE TABLE albums (
    id                     text PRIMARY KEY,
    name                   text NOT NULL DEFAULT '',
    album_type             text NOT NULL DEFAULT '',
    artist_ids             text[] NOT NULL DEFAULT '{}',
    images                 jsonb NOT NULL DEFAULT '[]'::jsonb,
    release_date           text NOT NULL DEFAULT '',
    release_date_precision text NOT NULL DEFAULT '',
    genres                 text[] NOT NULL DEFAULT '{}',
    copyrights             jsonb NOT NULL DEFAULT '[]'::jsonb,
    external_ids           jsonb NOT NULL DEFAULT '{}'::jsonb,
    external_urls          jsonb NOT NULL DEFAULT '{}'::jsonb,
    label                  text,
    popularity             integer,
    total_tracks           integer,
    href                   text NOT NULL DEFAULT '',
    uri                    text NOT NULL DEFAULT ''
);
CREATE INDEX albums_name_trgm ON albums USING gin (name gin_trgm_ops);

CREATE TABLE tracks (
    id            text PRIMARY KEY,
    name          text NOT NULL DEFAULT '',
    album_id      text NOT NULL DEFAULT '',
    artist_ids    text[] NOT NULL DEFAULT '{}',
    duration_ms   integer NOT NULL DEFAULT 0,
    disc_number   integer NOT NULL DEFAULT 0,
    track_number  integer NOT NULL DEFAULT 0,
    explicit      boolean NOT NULL DEFAULT false,
    popularity    integer,
    preview_url   text,
    is_local      boolean NOT NULL DEFAULT false,
    external_ids  jsonb NOT NULL DEFAULT '{}'::jsonb,
    external_urls jsonb NOT NULL DEFAULT '{}'::jsonb,
    href          text NOT NULL DEFAULT '',
    uri           text NOT NULL DEFAULT ''
);
CREATE INDEX tracks_album_id ON tracks (album_id);
CREATE INDEX tracks_artist_ids ON tracks USING gin (artist_ids);
CREATE INDEX tracks_name_trgm ON tracks USING gin (name gin_trgm_ops);

-- One row per play (your_spotify "infos"). duration_ms = full track length,
-- played_at = end of the play (Spotify recently-played and the importers).
CREATE TABLE plays (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id           text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    track_id          text NOT NULL,
    album_id          text NOT NULL,
    primary_artist_id text NOT NULL,
    artist_ids        text[] NOT NULL DEFAULT '{}',
    played_at         timestamptz NOT NULL,
    duration_ms       integer NOT NULL,
    blacklisted       boolean NOT NULL DEFAULT false,
    source            text NOT NULL,
    mongo_id          text UNIQUE
);
CREATE UNIQUE INDEX plays_user_track_time ON plays (user_id, track_id, played_at);
CREATE INDEX plays_user_time ON plays (user_id, played_at);
CREATE INDEX plays_user_artist ON plays (user_id, primary_artist_id);
CREATE INDEX plays_user_album ON plays (user_id, album_id);

-- Skip tracker: one row per finished playback of a track, from polling
-- "currently playing". progress_ms = furthest position seen.
CREATE TABLE playback_events (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    track_id    text NOT NULL,
    started_at  timestamptz NOT NULL,
    ended_at    timestamptz NOT NULL,
    progress_ms integer NOT NULL,
    duration_ms integer NOT NULL,
    skipped     boolean NOT NULL,
    end_reason  text NOT NULL,
    context_uri text,
    shuffle     boolean,
    device_name text
);
CREATE INDEX playback_events_user_time ON playback_events (user_id, started_at);
CREATE INDEX playback_events_user_track ON playback_events (user_id, track_id);

CREATE TABLE import_states (
    id         text PRIMARY KEY,
    user_id    text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type       text NOT NULL,
    status     text NOT NULL,
    total      integer NOT NULL DEFAULT 0,
    current    integer NOT NULL DEFAULT 0,
    files      jsonb NOT NULL DEFAULT '[]'::jsonb,
    error      text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX import_states_user ON import_states (user_id, created_at);

CREATE TABLE global_preferences (
    id                  integer PRIMARY KEY CHECK (id = 1),
    allow_registrations boolean NOT NULL DEFAULT true,
    allow_affinity      boolean NOT NULL DEFAULT true
);
INSERT INTO global_preferences (id) VALUES (1);

-- Web sessions. Only a keyed SHA-256 of the cookie value is stored.
CREATE TABLE sessions (
    token_hash   text PRIMARY KEY,
    user_id      text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user ON sessions (user_id);

-- OAuth 2.1 authorization server for MCP clients (ChatGPT, Claude).
CREATE TABLE oauth_clients (
    id                         text PRIMARY KEY,
    secret_hash                text,
    name                       text NOT NULL DEFAULT '',
    redirect_uris              text[] NOT NULL,
    token_endpoint_auth_method text NOT NULL DEFAULT 'none',
    created_at                 timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE oauth_codes (
    code_hash      text PRIMARY KEY,
    client_id      text NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    user_id        text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    redirect_uri   text NOT NULL,
    code_challenge text NOT NULL,
    scope          text NOT NULL DEFAULT '',
    resource       text NOT NULL DEFAULT '',
    expires_at     timestamptz NOT NULL,
    used_at        timestamptz
);

-- One grant = one authorization of a client by a user; tokens belong to a grant.
CREATE TABLE oauth_grants (
    id           text PRIMARY KEY,
    client_id    text NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    user_id      text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    scope        text NOT NULL DEFAULT '',
    resource     text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    revoked_at   timestamptz
);
CREATE INDEX oauth_grants_user ON oauth_grants (user_id);

CREATE TABLE oauth_tokens (
    token_hash text PRIMARY KEY,
    grant_id   text NOT NULL REFERENCES oauth_grants (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('access', 'refresh')),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    used_at    timestamptz
);
CREATE INDEX oauth_tokens_grant ON oauth_tokens (grant_id);

-- JSON in the shape of the your_spotify Mongo documents (API compatibility).
CREATE FUNCTION ys_track_json(t tracks) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_build_object(
        'id', t.id, 'name', t.name, 'album', t.album_id, 'artists', to_jsonb(t.artist_ids),
        'duration_ms', t.duration_ms, 'disc_number', t.disc_number, 'track_number', t.track_number,
        'explicit', t.explicit, 'popularity', t.popularity, 'preview_url', t.preview_url,
        'is_local', t.is_local, 'external_ids', t.external_ids, 'external_urls', t.external_urls,
        'href', t.href, 'type', 'track', 'uri', t.uri)
$$;

CREATE FUNCTION ys_light_track_json(t tracks) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_build_object(
        'id', t.id, 'name', t.name, 'artists', to_jsonb(t.artist_ids), 'album', t.album_id,
        'duration_ms', t.duration_ms)
$$;

CREATE FUNCTION ys_album_json(a albums) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_build_object(
        'id', a.id, 'name', a.name, 'album_type', a.album_type, 'artists', to_jsonb(a.artist_ids),
        'images', a.images, 'release_date', a.release_date,
        'release_date_precision', a.release_date_precision, 'genres', to_jsonb(a.genres),
        'copyrights', a.copyrights, 'external_ids', a.external_ids,
        'external_urls', a.external_urls, 'label', a.label, 'popularity', a.popularity,
        'total_tracks', a.total_tracks, 'href', a.href, 'type', 'album', 'uri', a.uri)
$$;

CREATE FUNCTION ys_light_album_json(a albums) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_build_object(
        'id', a.id, 'name', a.name, 'artists', to_jsonb(a.artist_ids), 'images', a.images)
$$;

CREATE FUNCTION ys_artist_json(a artists) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_build_object(
        'id', a.id, 'name', a.name, 'genres', to_jsonb(a.genres), 'images', a.images,
        'popularity', a.popularity,
        'followers', jsonb_build_object('href', NULL, 'total', a.followers),
        'external_urls', a.external_urls, 'href', a.href, 'type', 'artist', 'uri', a.uri)
$$;

CREATE FUNCTION ys_light_artist_json(a artists) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_build_object('id', a.id, 'name', a.name, 'images', a.images, 'genres', to_jsonb(a.genres))
$$;

-- Mongo $week: week of the year, weeks start on Sunday, days before the first
-- Sunday are week 0 (= strftime %U).
CREATE FUNCTION ys_week(ts timestamp) RETURNS integer LANGUAGE sql IMMUTABLE AS $$
    SELECT ((extract(doy FROM ts)::int - 1) + 7 - extract(dow FROM ts)::int) / 7
$$;

-- +goose Down
DROP FUNCTION ys_week(timestamp);
DROP FUNCTION ys_light_artist_json(artists);
DROP FUNCTION ys_artist_json(artists);
DROP FUNCTION ys_light_album_json(albums);
DROP FUNCTION ys_album_json(albums);
DROP FUNCTION ys_light_track_json(tracks);
DROP FUNCTION ys_track_json(tracks);
DROP TABLE oauth_tokens, oauth_grants, oauth_codes, oauth_clients, sessions, global_preferences,
    import_states, playback_events, plays, tracks, albums, artists, users;
