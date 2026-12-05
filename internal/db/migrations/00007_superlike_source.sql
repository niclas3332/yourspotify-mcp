-- +goose Up

-- Where a superlike came from: "Web-UI" or the name of the MCP client
-- (e.g. "Claude", "ChatGPT"). Empty for superlikes saved before this column.
ALTER TABLE superlikes ADD COLUMN source text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE superlikes DROP COLUMN source;
