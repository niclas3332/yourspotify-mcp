# Release notes

Newest version first. Each release also has a page on [GitHub](https://github.com/niclas3332/YourSpotify-extended/releases).

## v1.3.0 · 2026-12-14

### New: API keys

- Other programs (e.g. a music downloader) can read your backed up playlists and Liked Songs with an API key. Create and revoke keys in **Settings → API keys**.
- Read API under `/api/ext/v1`: list of playlists, tracks of the newest version, start a backup ([guide](https://github.com/niclas3332/YourSpotify-extended/blob/main/docs/api-keys.md)).
- Playlist backups now also store the ISRC of each track. All playlists are loaded once more on the first backup after the update; this creates no new versions.

### New: Optional telemetry

- `TELEMETRY=true` sends an anonymous usage ping once a day (see README). Off when the variable is missing.

### Update

Migration `00009_api_keys` runs on start. No new required settings.

## v1.2.0 · 2026-12-06

### New: English and German

- The web UI is available in English and German. Switch it in **Settings → Account**; the default is the browser language.
- Server pages (OAuth consent, shared Wrapped page) follow the browser language; without one they are English.
- Texts the app writes to Spotify (archive playlists, restored backups, export file names) use the UI language.
- README and MCP guide in English, with German versions (`README.de.md`, `docs/mcp.de.md`).

### New: Superlikes and contexts

- Like a song as often as you want (your own ranking) and assign moods or situations, e.g. “Party” or “Driving”. Stored only in the app, Spotify stays unchanged.
- MCP tools: `superlike_track`, `remove_superlike`, `get_superlikes`, `add_track_context`, `remove_track_context`, `get_track_contexts`, `get_tracks_by_context`.
- Page **Superlikes** with cover and play button, undo, and the source of each superlike (ChatGPT, Claude, web UI).

### New: Installation

- [`compose.yaml`](https://github.com/niclas3332/YourSpotify-extended/blob/main/compose.yaml): app and PostgreSQL with one `docker compose up -d`.
- [Install without Docker](https://github.com/niclas3332/YourSpotify-extended/blob/main/docs/install-without-docker.md) (build from source, systemd service).
- Unraid template for Community Applications.
- README for beginners with screenshots; common problems and developer notes in their own files.

### New: Release notes in the app

- Click the version number at the bottom of the sidebar to see these release notes.
- Builds between releases show the last release plus the number of changes since then (e.g. `v1.2.0+2`) instead of a commit hash.

### Fixes

- Superlikes list no longer overflows on phones.

### Update

Migrations `00006_superlikes_contexts` and `00007_superlike_source` run on start. No new required settings.

## v1.1.0 · 2026-12-04

### New: Wrapped

- An AI builds your own music recap as a website over MCP (`save_wrapped`): HTML, JS, CSS, SVG, images. It is stored in the app. With `id` a Wrapped can be replaced, the link stays the same. Also `list_wrapped` and `get_wrapped`.
- Statistics tools now return `image_url` (album cover or artist photo).
- Page **Wrapped** with cards and ZIP upload, detail page with full screen, replace by ZIP and delete, hint on the home page.
- Sharing: own public link per Wrapped (`/w/<token>`), can be turned on and off, with preview tags for messengers.

### Security

- Wrapped content runs in a sandbox on its own domain (`WRAPPED_URL`), without access to the app, cookies or API. Embedded Spotify players play there.
- Write API requests from foreign origins are rejected with 403.

### Update

New variable `WRAPPED_URL` (e.g. `https://music-wrapped.example.com`); the domain must point to the same container. Migration `00005_wrapped` runs on start.

## v1.0.0 · 2026-12-04

First version of the your_spotify rewrite in Go.

- All statistics and pages of your_spotify, data taken over from MongoDB
- MCP server with OAuth for Claude and ChatGPT (statistics, playlists, liked songs, playback)
- Skip tracker, listening sources with detail page, Spotify top lists over time
- Playlist backups and cleanup (including track relinking and availability in the country of the account)
- `/metrics` for Prometheus
