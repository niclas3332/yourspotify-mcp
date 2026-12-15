[Deutsch](install-without-docker.de.md) | **English**

# Install without Docker

This guide installs yourspotify-extended directly on a Linux server (Debian/Ubuntu commands; other distributions work the same way with their package manager). The result is a single program file that runs as a systemd service, plus a PostgreSQL database.

Easier: with Docker it is one command, see [README → Docker Compose](../README.md#steps-24-the-quick-way-docker-compose-recommended).

## What you need

| Software | Version | Needed for |
|---|---|---|
| [Go](https://go.dev/dl/) | 1.26 or newer | building the app |
| [Node.js](https://nodejs.org/) | 22 or newer (with npm) | building the web UI |
| [PostgreSQL](https://www.postgresql.org/download/) | 16 or newer | the database |
| git | any | downloading the code |

Go and Node.js are only needed for building. The finished program file has no dependencies, you can also build it on another computer and copy it to the server.

You also need the Spotify app from [README → Step 1](../README.md#step-1-create-a-spotify-app).

## Step 1: Set up PostgreSQL

```sh
sudo apt install postgresql
```

Create a database user and a database. Replace `A_SECURE_PASSWORD` (letters and digits only, e.g. from `openssl rand -hex 24`):

```sh
sudo -u postgres psql -c "CREATE USER yourspotify WITH PASSWORD 'A_SECURE_PASSWORD';"
sudo -u postgres createdb -O yourspotify yourspotify
```

The app creates its tables itself on the first start, including the PostgreSQL extension `pg_trgm` (part of the normal PostgreSQL packages).

## Step 2: Build the app

```sh
git clone https://github.com/niclas3332/YourSpotify-extended.git
cd YourSpotify-extended

# web UI (ends up inside the program file)
cd web
npm ci
npm run build
cd ..

# program file
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X yourspotify-extended/internal/httpapi.Version=$(git describe --tags --always)" -o yourspotify-extended ./cmd/app
```

The result is the file `yourspotify-extended`. To build for another system, set e.g. `GOOS=linux GOARCH=arm64` in front of `go build` (Raspberry Pi 4/5).

## Step 3: Install

```sh
# system user without login
sudo useradd --system --home /var/lib/yourspotify-extended --shell /usr/sbin/nologin yourspotify

# program file
sudo install -m 755 yourspotify-extended /usr/local/bin/yourspotify-extended
```

## Step 4: Settings

The app reads its settings from environment variables. Create the file `/etc/yourspotify-extended.env`:

```env
DATABASE_URL=postgres://yourspotify:A_SECURE_PASSWORD@localhost:5432/yourspotify?sslmode=disable
SPOTIFY_CLIENT_ID=your_client_id
SPOTIFY_CLIENT_SECRET=your_client_secret
SESSION_KEY=a_long_random_string
BASE_URL=https://music.example.com
TIMEZONE=Europe/Berlin
HTTP_ADDR=127.0.0.1:8080
IMPORT_DIR=/var/lib/yourspotify-extended/imports
```

- `SESSION_KEY`: at least 32 characters, create one with `openssl rand -hex 32`.
- `BASE_URL`: the address you open the app with, without `/` at the end. It must match the redirect URI of your Spotify app.
- `HTTP_ADDR=127.0.0.1:8080`: the app only listens locally, a reverse proxy makes it reachable (step 6). Without a reverse proxy use `:8080`.
- All other settings: [`.env.example`](../.env.example).

The file contains your credentials, so only root may read it:

```sh
sudo chown root:root /etc/yourspotify-extended.env
sudo chmod 600 /etc/yourspotify-extended.env
```

## Step 5: systemd service

Create the file `/etc/systemd/system/yourspotify-extended.service`:

```ini
[Unit]
Description=yourspotify-extended
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
User=yourspotify
EnvironmentFile=/etc/yourspotify-extended.env
ExecStart=/usr/local/bin/yourspotify-extended serve
StateDirectory=yourspotify-extended
Restart=on-failure
RestartSec=5
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
```

`StateDirectory` creates `/var/lib/yourspotify-extended` for the user `yourspotify`; uploaded Spotify data exports are stored there until the import is done.

Start the service and turn on autostart:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now yourspotify-extended
sudo systemctl status yourspotify-extended
```

Logs: `sudo journalctl -u yourspotify-extended -f`

## Step 6: HTTPS with a reverse proxy

Claude and ChatGPT need a public HTTPS address. An easy way is [Caddy](https://caddyserver.com/), which gets the certificate itself. `/etc/caddy/Caddyfile`:

```
music.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

Nginx, Traefik or a Cloudflare Tunnel work too. The paths `/mcp`, `/oauth/` and `/.well-known/` must reach the app unchanged.

## Step 7: Log in

Open `BASE_URL` and continue with [README → Step 5](../README.md#step-5-log-in). The first account that logs in becomes admin.

## Update

Installed before the rename to YourSpotify-extended? Then your folder, program file and service are still named `yourspotify-mcp`: use that name instead of `YourSpotify-extended`/`yourspotify-extended` in the commands below.

```sh
cd YourSpotify-extended
git pull
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X yourspotify-extended/internal/httpapi.Version=$(git describe --tags --always)" -o yourspotify-extended ./cmd/app
sudo install -m 755 yourspotify-extended /usr/local/bin/yourspotify-extended
sudo systemctl restart yourspotify-extended
```

Database changes run automatically on start.

## Backup

Everything is in the database:

```sh
sudo -u postgres pg_dump -Fc yourspotify > yourspotify-$(date +%F).dump
```
