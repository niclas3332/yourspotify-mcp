-- +goose Up

-- "Wrapped" pages made by an AI client (MCP save_wrapped) or uploaded as ZIP:
-- a small static website (index.html plus assets) per entry. They are served
-- sandboxed under /wrapped-view/ and can be shared with a secret link (/w/<share_token>).
CREATE TABLE wrapped (
    id          text PRIMARY KEY,
    user_id     text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title       text NOT NULL,
    summary     text NOT NULL DEFAULT '',
    period_from date,
    period_to   date,
    cover_url   text NOT NULL DEFAULT '',   -- https image for cards and link previews
    created_by  text NOT NULL DEFAULT '',   -- MCP client name or "ZIP-Upload"
    share_token text UNIQUE,                -- NULL: not shared
    file_count  int NOT NULL DEFAULT 0,
    size_bytes  bigint NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX wrapped_user ON wrapped (user_id, created_at DESC);

CREATE TABLE wrapped_files (
    wrapped_id   text NOT NULL REFERENCES wrapped (id) ON DELETE CASCADE,
    path         text NOT NULL,             -- relative, e.g. index.html, img/logo.svg
    content_type text NOT NULL,
    data         bytea NOT NULL,
    PRIMARY KEY (wrapped_id, path)
);

-- +goose Down
DROP TABLE wrapped_files;
DROP TABLE wrapped;
