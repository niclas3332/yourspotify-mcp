**Deutsch** | [English](install-without-docker.md)

# Installation ohne Docker

Diese Anleitung installiert yourspotify-extended direkt auf einem Linux-Server (Befehle für Debian/Ubuntu; andere Distributionen funktionieren genauso mit ihrem Paketmanager). Am Ende läuft eine einzelne Programmdatei als systemd-Dienst, dazu eine PostgreSQL-Datenbank.

Einfacher geht es mit Docker, dort ist es ein Befehl, siehe [README → Docker Compose](../README.de.md#schritte-24-schnell-docker-compose-empfohlen).

## Was du brauchst

| Software | Version | Wofür |
|---|---|---|
| [Go](https://go.dev/dl/) | 1.26 oder neuer | App bauen |
| [Node.js](https://nodejs.org/) | 22 oder neuer (mit npm) | Web-Oberfläche bauen |
| [PostgreSQL](https://www.postgresql.org/download/) | 16 oder neuer | Datenbank |
| git | beliebig | Code herunterladen |

Go und Node.js brauchst du nur zum Bauen. Die fertige Programmdatei hat keine Abhängigkeiten, du kannst sie auch auf einem anderen Rechner bauen und auf den Server kopieren.

Außerdem brauchst du die Spotify-App aus [README → Schritt 1](../README.de.md#schritt-1-spotify-app-anlegen).

## Schritt 1: PostgreSQL einrichten

```sh
sudo apt install postgresql
```

Lege einen Datenbank-User und eine Datenbank an. Ersetze `EIN_SICHERES_PASSWORT` (nur Buchstaben und Ziffern, z. B. aus `openssl rand -hex 24`):

```sh
sudo -u postgres psql -c "CREATE USER yourspotify WITH PASSWORD 'EIN_SICHERES_PASSWORT';"
sudo -u postgres createdb -O yourspotify yourspotify
```

Die Tabellen legt die App beim ersten Start selbst an, auch die PostgreSQL-Erweiterung `pg_trgm` (Teil der normalen PostgreSQL-Pakete).

## Schritt 2: App bauen

```sh
git clone https://github.com/niclas3332/YourSpotify-extended.git
cd YourSpotify-extended

# Web-Oberfläche (landet in der Programmdatei)
cd web
npm ci
npm run build
cd ..

# Programmdatei
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X yourspotify-extended/internal/httpapi.Version=$(git describe --tags --always)" -o yourspotify-extended ./cmd/app
```

Ergebnis ist die Datei `yourspotify-extended`. Für ein anderes System setzt du z. B. `GOOS=linux GOARCH=arm64` vor `go build` (Raspberry Pi 4/5).

## Schritt 3: Installieren

```sh
# System-User ohne Login
sudo useradd --system --home /var/lib/yourspotify-extended --shell /usr/sbin/nologin yourspotify

# Programmdatei
sudo install -m 755 yourspotify-extended /usr/local/bin/yourspotify-extended
```

## Schritt 4: Einstellungen

Die App liest ihre Einstellungen aus Umgebungsvariablen. Lege die Datei `/etc/yourspotify-extended.env` an:

```env
DATABASE_URL=postgres://yourspotify:EIN_SICHERES_PASSWORT@localhost:5432/yourspotify?sslmode=disable
SPOTIFY_CLIENT_ID=deine_client_id
SPOTIFY_CLIENT_SECRET=dein_client_secret
SESSION_KEY=eine_lange_zufallszeichenkette
BASE_URL=https://music.example.com
TIMEZONE=Europe/Berlin
HTTP_ADDR=127.0.0.1:8080
IMPORT_DIR=/var/lib/yourspotify-extended/imports
```

- `SESSION_KEY`: mindestens 32 Zeichen, erzeugen mit `openssl rand -hex 32`.
- `BASE_URL`: die Adresse, unter der du die App öffnest, ohne `/` am Ende. Sie muss zur Redirect-URI deiner Spotify-App passen.
- `HTTP_ADDR=127.0.0.1:8080`: Die App lauscht nur lokal, ein Reverse Proxy macht sie erreichbar (Schritt 6). Ohne Reverse Proxy nimm `:8080`.
- Alle weiteren Einstellungen: [`.env.example`](../.env.example).

Die Datei enthält deine Zugangsdaten, deshalb darf nur root sie lesen:

```sh
sudo chown root:root /etc/yourspotify-extended.env
sudo chmod 600 /etc/yourspotify-extended.env
```

## Schritt 5: systemd-Dienst

Lege die Datei `/etc/systemd/system/yourspotify-extended.service` an:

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

`StateDirectory` legt `/var/lib/yourspotify-extended` für den User `yourspotify` an. Dort liegen hochgeladene Spotify-Datenexporte, bis der Import fertig ist.

Dienst starten und Autostart einschalten:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now yourspotify-extended
sudo systemctl status yourspotify-extended
```

Logs: `sudo journalctl -u yourspotify-extended -f`

## Schritt 6: HTTPS mit Reverse Proxy

Claude und ChatGPT brauchen eine öffentliche HTTPS-Adresse. Einfach geht das mit [Caddy](https://caddyserver.com/), der das Zertifikat selbst holt. `/etc/caddy/Caddyfile`:

```
music.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

Nginx, Traefik oder ein Cloudflare Tunnel gehen auch. Die Pfade `/mcp`, `/oauth/` und `/.well-known/` müssen unverändert bei der App ankommen.

## Schritt 7: Anmelden

Öffne `BASE_URL` und mach weiter mit [README → Schritt 5](../README.de.md#schritt-5-anmelden). Der erste Account, der sich anmeldet, wird Admin.

## Aktualisieren

Vor der Umbenennung in YourSpotify-extended installiert? Dann heißen Ordner, Programmdatei und Dienst noch `yourspotify-mcp`: nimm in den Befehlen unten diesen Namen statt `YourSpotify-extended`/`yourspotify-extended`.

```sh
cd YourSpotify-extended
git pull
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X yourspotify-extended/internal/httpapi.Version=$(git describe --tags --always)" -o yourspotify-extended ./cmd/app
sudo install -m 755 yourspotify-extended /usr/local/bin/yourspotify-extended
sudo systemctl restart yourspotify-extended
```

Datenbank-Änderungen laufen beim Start automatisch.

## Backup

Alles liegt in der Datenbank:

```sh
sudo -u postgres pg_dump -Fc yourspotify > yourspotify-$(date +%F).dump
```
