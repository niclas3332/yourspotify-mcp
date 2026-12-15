[Deutsch](development.de.md) | **English**

# For developers

## Structure

| Path | Content |
|---|---|
| `cmd/app` | Commands `serve`, `migrate`, `import-mongo`, `compare`, `healthcheck` |
| `internal/db` | Migrations (goose), shared queries |
| `internal/spotify` | Web API client (token refresh, rate limits) |
| `internal/tracker` | recently-played poller and skip tracker |
| `internal/stats`, `internal/httpapi` | Statistics SQL and REST API (same routes as your_spotify) |
| `internal/oauth`, `internal/mcpserver` | OAuth 2.1 server and MCP tools |
| `internal/importer` | Import of the Spotify data exports |
| `internal/playlists` | Playlist backup and cleanup |
| `internal/wrapped` | Wrapped pages: storage, ZIP upload, signed view tokens |
| `internal/mongoimport` | Takeover of the data from the your_spotify MongoDB |
| `internal/telemetry` | Optional daily usage ping (`TELEMETRY=true`, see README) |
| `web/` | React SPA (Vite), embedded into the binary |
| `compose.yaml` | Docker Compose setup (app + PostgreSQL) |
| `docs/` | MCP guide, API of the new features, feature inventory of the original (the last two in German) |

## Local development

```sh
docker run -d --name ys-pg -p 54329:5432 -e POSTGRES_USER=dev -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=yourspotify pgvector/pgvector:pg18
go test ./...                      # uses its own database per test on this server
DATABASE_URL=postgres://dev:dev@localhost:54329/yourspotify?sslmode=disable \
SPOTIFY_CLIENT_ID=... SPOTIFY_CLIENT_SECRET=... SESSION_KEY=$(openssl rand -hex 32) \
go run ./cmd/app serve
cd web && npm install && npx vite   # UI with proxy to :8080
```

The checks before a commit are listed in [`AGENTS.md`](../AGENTS.md) (German).

## Security

- Wrapped content runs in a sandbox, without access to the app, cookies or API.
- The server rejects write API requests from foreign origins with 403.
- Only admins can connect the MCP server.

## Image

GitHub Actions builds the image `ghcr.io/niclas3332/yourspotify-extended:latest` on every push to `main`, and additionally `:X.Y.Z` for tags `vX.Y.Z`.
