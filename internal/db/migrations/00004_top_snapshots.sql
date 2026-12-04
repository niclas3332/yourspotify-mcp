-- +goose Up

-- Spotify's own top lists (GET /me/top/tracks|artists), checked daily. A new
-- row is written only when the list changed; last_checked_at shows until
-- when it was unchanged.
CREATE TABLE spotify_top_snapshots (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind            text NOT NULL,  -- tracks, artists
    time_range      text NOT NULL,  -- short_term (~4 weeks), medium_term (~6 months), long_term (~1 year)
    taken_at        timestamptz NOT NULL DEFAULT now(),
    last_checked_at timestamptz NOT NULL DEFAULT now(),
    ids             text[] NOT NULL, -- in rank order
    items           jsonb NOT NULL   -- items exactly as Spotify sent them
);
CREATE INDEX spotify_top_snapshots_user ON spotify_top_snapshots (user_id, kind, time_range, taken_at DESC);

-- +goose Down
DROP TABLE spotify_top_snapshots;
