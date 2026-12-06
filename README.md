[Deutsch](README.de.md) | **English**

# yourspotify-mcp

**Your Spotify statistics on your own server, and an AI (Claude, ChatGPT) that can read them and control your music.**

The app permanently stores what you listen to on Spotify and shows you statistics about it: top songs, listening times, skips, listening sources, calendar and more. It is a rewrite of [your_spotify](https://github.com/Yooooomi/your_spotify), written in Go with PostgreSQL, and has many additional features. The most important one: an **MCP server**. With it you can tell Claude or ChatGPT:

- “What did I listen to most this week?”
- “Make me a playlist of my forgotten favorite songs.”
- “Give the current song a superlike, it really hits when I'm drunk.”
- “Build me a Wrapped for 2026.”

---

## Features

| Feature | What it does |
|---|---|
| **Statistics** | All pages of your_spotify: top songs, artists, albums, listening time, sessions, comparison with other users |
| **AI connection (MCP)** | Claude and ChatGPT connect via OAuth and can read statistics, edit playlists, like songs and control playback ([guide](docs/mcp.md)) |
| **Skip tracker** | Checks every 10 seconds what is playing and remembers which songs you skip. Spotify itself does not store skips. |
| **Listening sources** | Stores where a song was started from (Liked Songs, playlist, album, search). Skips count per source. |
| **Superlikes and contexts** | Like songs as often as you want (your own ranking) and assign moods, e.g. “Drunk / Party” or “Driving”. Stored only in the app, Spotify stays unchanged. |
| **Playlist backup** | Saves your Liked Songs and playlists as versions every 6 hours. Restore and export are possible. |
| **Clean up** | Finds songs you have not listened to for a long time, often skip or have twice, and moves them to an archive playlist. With undo. |
| **Forgotten favorites** | Songs you used to listen to a lot and have not played for a long time |
| **Listening calendar** | Heatmap per day with streaks |
| **Spotify top lists over time** | Spotify only shows the current top lists. The app saves them daily and shows risers and fallers. |
| **Wrapped** | An AI builds your own year in review as a website. You can share it with a link. |
| **Data export import** | Imports your complete Spotify history from the data export, including plays from before the installation |
| **English and German** | The web UI is available in English and German. Switch it in **Settings → Account**; the default is the browser language. |

---

## Installation

### What you need

- A server or PC that runs **Docker** (e.g. Unraid, Synology, a Linux server, a Raspberry Pi 4/5)
- A **Spotify account**. Play/pause/next needs Spotify Premium, statistics do not.
- For the AI connection: a **public HTTPS address**, e.g. via a reverse proxy (Nginx Proxy Manager, Caddy, Traefik) or a Cloudflare Tunnel. For statistics in your home network only, a local address is enough.

> **Without Docker:** See [Install without Docker](docs/install-without-docker.md) (build from source, systemd service).

> **Unraid:** There is a ready-made template: [`deploy/unraid/yourspotify-mcp.xml`](deploy/unraid/yourspotify-mcp.xml). Do step 1 and 2, then enter the values from step 3 in the fields of the template and start the container.

### Step 1: Create a Spotify app

1. Open the [Spotify Developer Dashboard](https://developer.spotify.com/dashboard) and log in.
2. Click **Create app**.
3. Under **Redirect URIs** enter your address plus `/api/oauth/spotify/callback`, e.g.
   `https://music.example.com/api/oauth/spotify/callback`. Only for a quick local test, `http://127.0.0.1:8080/api/oauth/spotify/callback` works too (Spotify accepts `http://` only for `127.0.0.1`, not for `localhost`).
4. Select **Web API** and save.
5. Open the app and write down the **Client ID** and **Client Secret** (under “View client secret”).
6. Spotify apps start in development mode. Under **User Management**, add every Spotify account that should use the app, including your own.

### Steps 2–4 the quick way: Docker Compose (recommended)

[`compose.yaml`](compose.yaml) starts everything the app needs: the app and a PostgreSQL database.

```sh
mkdir yourspotify && cd yourspotify
curl -O https://raw.githubusercontent.com/niclas3332/yourspotify-mcp/main/compose.yaml
curl -o .env https://raw.githubusercontent.com/niclas3332/yourspotify-mcp/main/.env.example
```

Open `.env` and fill in:

| Value | What to enter |
|---|---|
| `SPOTIFY_CLIENT_ID`, `SPOTIFY_CLIENT_SECRET` | From your Spotify app (step 1) |
| `SESSION_KEY`, `POSTGRES_PASSWORD` | Two different random strings, each created with `openssl rand -hex 32` |
| `BASE_URL` | The address you open the app with, without `/` at the end. It must match the redirect URI from step 1. |

Then start it:

```sh
docker compose up -d
```

That's it, continue with [step 5](#step-5-log-in). To update later: `docker compose pull && docker compose up -d`.

**Without Docker Compose** you can do steps 2–4 by hand:

### Step 2: Start the database

The app needs PostgreSQL (version 16 or newer). If you do not have a database yet:

```sh
docker network create yourspotify

docker run -d --name yourspotify-db --network yourspotify \
  -e POSTGRES_USER=yourspotify \
  -e POSTGRES_PASSWORD=A_SECURE_PASSWORD \
  -e POSTGRES_DB=yourspotify \
  -v yourspotify-db:/var/lib/postgresql \
  --restart unless-stopped \
  postgres:18
```

### Step 3: Create the settings

Create a file `yourspotify.env` (template: [`.env.example`](.env.example)):

```env
DATABASE_URL=postgres://yourspotify:A_SECURE_PASSWORD@yourspotify-db:5432/yourspotify?sslmode=disable
SPOTIFY_CLIENT_ID=your_client_id
SPOTIFY_CLIENT_SECRET=your_client_secret
SESSION_KEY=a_long_random_string_here
BASE_URL=https://music.example.com
TIMEZONE=Europe/Berlin
```

- `SESSION_KEY`: at least 32 characters. Create one with `openssl rand -hex 32`.
- `BASE_URL`: the address where you open the app, **without** `/` at the end. It must match the redirect URI from step 1.

Do not give this file to anyone, it contains your credentials.

### Step 4: Start the app

```sh
docker run -d --name yourspotify-mcp --network yourspotify \
  --env-file yourspotify.env \
  -p 8080:8080 \
  --restart unless-stopped \
  ghcr.io/niclas3332/yourspotify-mcp:latest
```

The app creates the database tables itself on the first start.

You would rather build the image yourself? Clone the repo and run `docker build -f deploy/docker/Dockerfile -t yourspotify-mcp .`, then use `yourspotify-mcp` instead of `ghcr.io/...` in the command above.

### Step 5: Log in

1. Open `BASE_URL` in the browser (locally e.g. `http://SERVER-IP:8080`).
2. Click **Log in with Spotify**.
3. **The first account that logs in becomes admin.** Only admins can connect the AI.

From now on the app collects everything you listen to. Spotify only returns the last 50 songs, so the statistics fill up slowly at first.

### Step 6 (optional): Import your old history

1. Request your data from Spotify under [Privacy settings](https://www.spotify.com/account/privacy/). Best choose the **Extended streaming history**, it contains everything since the start of your account. This takes a few days.
2. Upload the files in the app under **Settings → Account** (section Import).

### Step 7 (optional): Connect Claude or ChatGPT

In short: In Claude, go to **Settings → Connectors → Add custom connector**, enter the address `BASE_URL/mcp` and log in with Spotify. The detailed guide for Claude, Claude Code and ChatGPT is in [docs/mcp.md](docs/mcp.md).

---

## Common problems

| Problem | Solution |
|---|---|
| Spotify reports “INVALID_CLIENT: Invalid redirect URI” | The redirect URI in the Spotify dashboard must be exactly `BASE_URL` + `/api/oauth/spotify/callback`. Watch out for `http`/`https` and the `/` at the end. |
| Login does not work for a second account | Add the account in the Spotify dashboard under **User Management**. New sign-ups can also be turned off in the settings of the app. |
| “No active device” when playing | Open Spotify on a device once and play something briefly. Play/pause needs Spotify Premium. |
| Claude or ChatGPT cannot reach the MCP server | `BASE_URL` must be reachable from the internet via HTTPS, and the paths `/mcp`, `/oauth/` and `/.well-known/` must reach the app unchanged. |
| Statistics are almost empty | Normal at the start. Import your old history (step 6). |

---

## Further settings

All variables with explanations are in [`.env.example`](.env.example). The most important optional ones:

| Variable | Meaning |
|---|---|
| `WRAPPED_URL` | Own domain for Wrapped pages (e.g. `https://music-wrapped.example.com`) that points to the same container. Only with it do embedded Spotify players play in Chrome. |
| `SKIP_TRACKER` | `false` turns off the skip tracker (default: `true`) |
| `PLAYLIST_BACKUP_INTERVAL` | Interval of the playlist backups (default: `6h`) |
| `METRICS_TOKEN` | Enables `/metrics` for Prometheus (request with `Authorization: Bearer <token>`) |
| `MONGO_URI` | Only for taking over the data of an old your_spotify installation (see below) |

### Moving from your_spotify

```sh
docker exec yourspotify-mcp app import-mongo --mongo mongodb://HOST:27017/your_spotify
```

Only reads from the old MongoDB and changes nothing there. Can be run multiple times: existing users and plays stay, missing ones are added.

---

## For developers

### Structure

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
| `web/` | React SPA (Vite), embedded into the binary |
| `compose.yaml` | Docker Compose setup (app + PostgreSQL) |
| `docs/` | MCP guide, API of the new features, feature inventory of the original (the last two in German) |

### Local development

```sh
docker run -d --name ys-pg -p 54329:5432 -e POSTGRES_USER=dev -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=yourspotify pgvector/pgvector:pg18
go test ./...                      # uses its own database per test on this server
DATABASE_URL=postgres://dev:dev@localhost:54329/yourspotify?sslmode=disable \
SPOTIFY_CLIENT_ID=... SPOTIFY_CLIENT_SECRET=... SESSION_KEY=$(openssl rand -hex 32) \
go run ./cmd/app serve
cd web && npm install && npx vite   # UI with proxy to :8080
```

The checks before a commit are listed in [`AGENTS.md`](AGENTS.md) (German).

### Security

- Wrapped content runs in a sandbox, without access to the app, cookies or API.
- The server rejects write API requests from foreign origins with 403.
- Only admins can connect the MCP server.

### Image

GitHub Actions builds the image `ghcr.io/niclas3332/yourspotify-mcp:latest` on every push to `main`, and additionally `:X.Y.Z` for tags `vX.Y.Z`.

---

## License

[GPL-3.0](LICENSE), like the original [your_spotify](https://github.com/Yooooomi/your_spotify).
