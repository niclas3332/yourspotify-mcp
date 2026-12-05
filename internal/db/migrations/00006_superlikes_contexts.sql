-- +goose Up
CREATE TABLE superlikes (user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE, track_id text NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
CREATE INDEX superlikes_user_time ON superlikes(user_id, created_at DESC);
CREATE INDEX superlikes_user_track ON superlikes(user_id, track_id, created_at DESC);
CREATE TABLE contexts (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE, name text NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
CREATE UNIQUE INDEX contexts_user_name ON contexts(user_id, lower(trim(name)));
CREATE TABLE track_contexts (user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE, track_id text NOT NULL, context_id bigint NOT NULL REFERENCES contexts(id) ON DELETE CASCADE, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(user_id, track_id, context_id));
CREATE INDEX track_contexts_context ON track_contexts(user_id, context_id);
-- +goose Down
DROP TABLE track_contexts;
DROP TABLE contexts;
DROP TABLE superlikes;
