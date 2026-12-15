[Deutsch](README.de.md) | **English**

# YourSpotify-extended

**Your Spotify statistics on your own server, and an AI (Claude, ChatGPT) that can read them and control your music.**

The app permanently stores what you listen to on Spotify and shows you statistics about it: top songs, listening times, skips, listening sources, calendar and more. It is a rewrite of [your_spotify](https://github.com/Yooooomi/your_spotify), written in Go with PostgreSQL, and has many additional features. The most important one: an **MCP server**. With it you can tell Claude or ChatGPT:

- “What did I listen to most this week?”
- “Make me a playlist of my forgotten favorite songs.”
- “Give the current song a superlike, it really hits when I'm drunk.”
- “Build me a Wrapped for 2026.”

---

## Screenshots

<img src="docs/screenshots/desktop-home.png" alt="Home">

<table>
<tr>
<td width="50%"><img src="docs/screenshots/desktop-top-songs.png" alt="Top songs"><br><sub>Top songs</sub></td>
<td width="50%"><img src="docs/screenshots/desktop-song.png" alt="Song page"><br><sub>Song page</sub></td>
</tr>
<tr>
<td width="50%"><img src="docs/screenshots/desktop-skips.png" alt="Skips"><br><sub>Skips</sub></td>
<td width="50%"><img src="docs/screenshots/desktop-sources.png" alt="Listening sources"><br><sub>Listening sources</sub></td>
</tr>
<tr>
<td width="50%"><img src="docs/screenshots/desktop-calendar.png" alt="Listening calendar"><br><sub>Listening calendar</sub></td>
<td width="50%"><img src="docs/screenshots/desktop-cleanup.png" alt="Clean up"><br><sub>Clean up</sub></td>
</tr>
</table>

### On mobile

<p><img src="docs/screenshots/mobile-home.png" alt="Home on mobile" width="23%"> <img src="docs/screenshots/mobile-top-songs.png" alt="Top songs on mobile" width="23%"> <img src="docs/screenshots/mobile-song.png" alt="Song page on mobile" width="23%"> <img src="docs/screenshots/mobile-menu.png" alt="Navigation on mobile" width="23%"></p>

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
| **API keys** | Other programs (e.g. a music downloader) read your backed up playlists with an API key ([API](docs/api-keys.md)) |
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

> **Unraid:** Install it from **Apps**, or use the ready-made [template](https://github.com/niclas3332/unraid-templates/blob/main/templates/yourspotify-extended.xml). Do step 1 and 2, then enter the values from step 3 in the fields of the template and start the container.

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
curl -O https://raw.githubusercontent.com/niclas3332/YourSpotify-extended/main/compose.yaml
curl -o .env https://raw.githubusercontent.com/niclas3332/YourSpotify-extended/main/.env.example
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
docker run -d --name yourspotify-extended --network yourspotify \
  --env-file yourspotify.env \
  -p 8080:8080 \
  --restart unless-stopped \
  ghcr.io/niclas3332/yourspotify-extended:latest
```

The app creates the database tables itself on the first start.

You would rather build the image yourself? Clone the repo and run `docker build -f deploy/docker/Dockerfile -t yourspotify-extended .`, then use `yourspotify-extended` instead of `ghcr.io/...` in the command above.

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

Something does not work? See [Common problems](docs/troubleshooting.md).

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
| `TELEMETRY` | `true` sends an anonymous usage ping once a day (default: off, see [Telemetry](#telemetry)) |

### Moving from your_spotify

```sh
docker exec yourspotify-extended app import-mongo --mongo mongodb://HOST:27017/your_spotify
```

Only reads from the old MongoDB and changes nothing there. Can be run multiple times: existing users and plays stay, missing ones are added.

### Telemetry

Telemetry helps me see how many installations exist and whether they are used. It is **off** when the variable `TELEMETRY` is missing. The **Unraid template and [`.env.example`](.env.example) (Docker Compose) set `TELEMETRY=true`**. Without Docker or with your own settings file it stays off unless you add `TELEMETRY=true`.

When it is on, the app sends this data once a day (the first time one minute after the start) to `https://tracked.niclas.xyz/track`:

| Field | Content |
|---|---|
| `app` | Always `yourspotify-mcp` (name before the rename) |
| `id` | Random id of your installation (64 hex characters). It is created on the first send and stored in your database. |
| `version` | Version of the app, e.g. `1.2.0` |
| `arch` | CPU architecture, e.g. `amd64` or `arm64` |
| `has_users` | `true` if at least one Spotify account has logged in |
| `active_7d` | `true` if at least one play was saved in the last 7 days |
| `mcp_7d` | `true` if Claude, ChatGPT or another MCP client was used in the last 7 days |

Nothing else: no user names, no songs, no statistics, no addresses from your settings.

Every send is written to the log (line `telemetry: sending` with the exact data). If the server is not reachable, the data is dropped and not sent again.

**Turn it off:** remove the variable `TELEMETRY` or set it to `false`. Docker Compose: change the line in `.env`, then run `docker compose up -d`. Unraid: edit the container and set the field **Telemetry** to `false` or remove it.

The code that collects and sends the data: [`internal/telemetry/telemetry.go`](internal/telemetry/telemetry.go).

---

## More

- [Common problems](docs/troubleshooting.md)
- [Install without Docker](docs/install-without-docker.md)
- [Connect Claude, Claude Code and ChatGPT](docs/mcp.md)
- [Read playlists with an API key](docs/api-keys.md)
- [For developers](docs/development.md): structure, local development, security, image

---

## License

[GPL-3.0](LICENSE), like the original [your_spotify](https://github.com/Yooooomi/your_spotify).
