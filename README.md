# yourspotify-mcp

Nachbau von [your_spotify](https://github.com/Yooooomi/your_spotify) in Go mit PostgreSQL, plus:

- **MCP-Server** unter `/mcp` mit OAuth 2.1 (Dynamic Client Registration, PKCE) – direkt als Connector in Claude und ChatGPT nutzbar. Tools für Statistiken und Spotify (Playlists, Lieblingssongs, Wiedergabe, Suche). Siehe `docs/mcp.md`.
- **Skip-Tracker**: fragt alle 10 s den Player-Status ab und speichert jede Wiedergabe mit gehörter Zeit (`playback_events`). Spotifys Verlauf enthält keine Skips.
- **`/metrics`** im Prometheus-Format, geschützt mit `Authorization: Bearer $METRICS_TOKEN`.
- **Playlist-Backup**: Spotify hat keine Webhooks, deshalb prüft der Server alle 6 h (`PLAYLIST_BACKUP_INTERVAL`) Lieblingssongs und Playlists und speichert bei Änderungen eine neue Version (Verlauf mit +/−, Wiederherstellen, Export). Songs fremder Playlists gibt Spotify seit 02/2026 nicht mehr heraus.
- **Aufräumen**: Lieblingssongs und eigene Playlists nach „lange nicht gehört“, „oft übersprungen“, „doppelt“ filtern und in eine Ablage-Playlist verschieben, mit Rückgängig.
- **Vergessene Favoriten** und **Hör-Kalender** (Heatmap pro Tag, Serien).
- **Hörquellen**: Zu jedem Play wird gespeichert, woher er gestartet wurde (Lieblingssongs, Playlist, Album, Suche). Skips werden immer pro Quelle ausgewertet: ein Song, der beim Runterhören der Lieblingssongs übersprungen, in einer Mood-Playlist aber gehört wird, gilt nicht als „mag ich nicht“.
- **Spotify-Top-Listen im Verlauf**: Spotify zeigt nur die aktuellen Top-Songs/-Künstler (4 Wochen, 6 Monate, 1 Jahr). Der Server speichert sie täglich (neuer Schnappschuss nur bei Änderung) und zeigt Auf-/Absteiger, Neueinsteiger und Rausgefallene.
- **Alles speichern**: jede recently-played-Antwort roh (`recent_plays_raw`), beim Skip-Tracker der komplette Player-Zustand (Gerät, Lautstärke, Repeat, Pausen, Startgrund, Podcasts), beim Import jeder Eintrag des Datenexports mit allen Feldern (`streaming_history`, auch < 30 s, Podcasts, `skipped`, `reason_start/end`), bei Playlist-Backups auch Beschreibung, Sichtbarkeit, Bild, `added_by` und lokale Dateien.
- **Superlikes und Kontexte**: Songs beliebig oft „superliken“ (eigene Rangliste) und frei benannten Kontexten wie „Suff / Party“ oder „Autofahren“ zuordnen, in der Web-UI oder per MCP („Gib dem aktuellen Song einen Superlike“). Nur lokal gespeichert, Spotify bleibt unverändert.
- **Wrapped**: Eine KI baut über MCP (`save_wrapped`) einen eigenen Jahresrückblick als Website (HTML, JS, CSS, SVG, Bilder) und legt ihn in der App ab; alternativ ZIP-Upload in der Seite „Wrapped“. Jedes Wrapped lässt sich einzeln mit einem öffentlichen Link teilen (`/w/<token>`). Der Inhalt läuft in einer Sandbox auf eigener Domain (`WRAPPED_URL`), ohne Zugriff auf App, Cookies oder API.
- Admins können andere Accounts schreibgeschützt ansehen (Settings > Admin > Ansehen).
- Web-UI (React/Vite) mit allen Seiten von your_spotify und einer Seite „Skips“.
- API der neuen Funktionen: `docs/api-aufraeumen-backup.md`.

## Aufbau

| Pfad | Inhalt |
|---|---|
| `cmd/app` | Befehle `serve`, `migrate`, `import-mongo`, `compare`, `healthcheck` |
| `internal/db` | Migrationen (goose), gemeinsame Queries |
| `internal/spotify` | Web-API-Client (Dev-Mode-Endpunkte seit 03/2026, Token-Refresh, 429) |
| `internal/tracker` | recently-played-Poller (wie your_spotify) und Skip-Tracker |
| `internal/stats`, `internal/httpapi` | Statistik-SQL und REST-API (gleiche Routen wie your_spotify) |
| `internal/oauth`, `internal/mcpserver` | OAuth-Server und MCP-Tools |
| `internal/importer` | Import der Spotify-Datenexporte (privacy, full-privacy) |
| `internal/playlists` | Playlist-Backup (Versionen) und Aufräumen (Ablage, Rückgängig) |
| `internal/wrapped` | Wrapped-Seiten: Speicher, ZIP-Upload, signierte View-Tokens |
| `internal/mongoimport` | Übernahme der Daten aus der your_spotify-MongoDB |
| `web/` | React-SPA, wird ins Binary eingebettet |
| `docs/your_spotify-inventar.md` | Funktionsinventar des Originals |

## Konfiguration

Siehe `.env.example`. Pflicht: `DATABASE_URL`, `SPOTIFY_CLIENT_ID`, `SPOTIFY_CLIENT_SECRET`, `SESSION_KEY` (≥ 32 Zeichen), `BASE_URL`.
Optional `WRAPPED_URL` (z. B. `https://music-wrapped.example.com`): eigene Domain für Wrapped-Inhalte, die auf denselben Container zeigt. Dort liefert der Server nur `/wrapped-view/…` aus, die Seiten behalten ihren eigenen Ursprung (`allow-same-origin`), damit eingebettete Spotify-Player abspielen. Ohne `WRAPPED_URL` laufen die Inhalte unter `BASE_URL` mit undurchsichtigem Ursprung; Chromium spielt dann keine Spotify-Player ab.
Schreibende API-Anfragen (`POST`, `PUT`, `PATCH`, `DELETE` unter `/api/`) von einem fremden Ursprung lehnt der Server mit 403 ab (`Sec-Fetch-Site`/`Origin`), weil das Session-Cookie `SameSite=Lax` auch von anderen Subdomains mitgeschickt würde.
Im Spotify Developer Dashboard muss `BASE_URL + /api/oauth/spotify/callback` als Redirect-URI eingetragen sein (gleicher Pfad wie bei your_spotify).

## Lokal entwickeln

```sh
docker run -d --name ys-pg -p 54329:5432 -e POSTGRES_USER=dev -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=yourspotify pgvector/pgvector:pg18
go test ./...                      # nutzt pro Test eine eigene Datenbank auf diesem Server
DATABASE_URL=postgres://dev:dev@localhost:54329/yourspotify?sslmode=disable \
SPOTIFY_CLIENT_ID=... SPOTIFY_CLIENT_SECRET=... SESSION_KEY=$(openssl rand -hex 32) \
go run ./cmd/app serve
cd web && npm install && npx vite   # UI mit Proxy auf :8080
```

## Daten aus your_spotify übernehmen

```sh
app import-mongo --mongo mongodb://HOST:27017/your_spotify
```

Liest nur aus Mongo. Mehrfach ausführbar: vorhandene User (inkl. neuer Tokens) und Plays bleiben, fehlende Plays kommen dazu.

## Zahlen gegen your_spotify prüfen

```sh
app compare --ref http://localhost:18080/api --own http://localhost:8080/api --user <userId> --mongo mongodb://localhost:27018/your_spotify
```

## Image

GitHub Actions baut bei jedem Push auf `main` `ghcr.io/niclas3332/yourspotify-mcp:latest` (nur Build, Tests laufen lokal).
