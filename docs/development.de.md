**Deutsch** | [English](development.md)

# Für Entwickler

## Aufbau

| Pfad | Inhalt |
|---|---|
| `cmd/app` | Befehle `serve`, `migrate`, `import-mongo`, `compare`, `healthcheck` |
| `internal/db` | Migrationen (goose), gemeinsame Queries |
| `internal/spotify` | Web-API-Client (Token-Refresh, Rate Limits) |
| `internal/tracker` | recently-played-Poller und Skip-Tracker |
| `internal/stats`, `internal/httpapi` | Statistik-SQL und REST-API (gleiche Routen wie your_spotify) |
| `internal/oauth`, `internal/mcpserver` | OAuth-2.1-Server und MCP-Tools |
| `internal/importer` | Import der Spotify-Datenexporte |
| `internal/playlists` | Playlist-Backup und Aufräumen |
| `internal/wrapped` | Wrapped-Seiten: Speicher, ZIP-Upload, signierte View-Tokens |
| `internal/mongoimport` | Übernahme der Daten aus der your_spotify-MongoDB |
| `internal/telemetry` | Optionaler täglicher Nutzungs-Ping (`TELEMETRY=true`, siehe README) |
| `web/` | React-SPA (Vite), wird ins Binary eingebettet |
| `compose.yaml` | Docker-Compose-Setup (App + PostgreSQL) |
| `docs/` | MCP-Anleitung, API der neuen Funktionen, Funktionsinventar des Originals |

## Lokal entwickeln

```sh
docker run -d --name ys-pg -p 54329:5432 -e POSTGRES_USER=dev -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=yourspotify pgvector/pgvector:pg18
go test ./...                      # nutzt pro Test eine eigene Datenbank auf diesem Server
DATABASE_URL=postgres://dev:dev@localhost:54329/yourspotify?sslmode=disable \
SPOTIFY_CLIENT_ID=... SPOTIFY_CLIENT_SECRET=... SESSION_KEY=$(openssl rand -hex 32) \
go run ./cmd/app serve
cd web && npm install && npx vite   # UI mit Proxy auf :8080
```

Prüfungen vor einem Commit stehen in [`AGENTS.md`](../AGENTS.md).

## Sicherheit

- Wrapped-Inhalte laufen in einer Sandbox, ohne Zugriff auf App, Cookies oder API.
- Schreibende API-Anfragen von fremden Ursprüngen lehnt der Server mit 403 ab.
- Den MCP-Server können nur Admins verbinden.

## Image

GitHub Actions baut bei jedem Push auf `main` das Image `ghcr.io/niclas3332/yourspotify-extended:latest`, bei Tags `vX.Y.Z` zusätzlich `:X.Y.Z`.
