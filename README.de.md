**Deutsch** | [English](README.md)

# yourspotify-mcp

**Deine Spotify-Statistiken auf deinem eigenen Server, und eine KI (Claude, ChatGPT), die sie lesen und deine Musik steuern kann.**

Die App speichert dauerhaft, was du auf Spotify hörst, und zeigt dir dazu Statistiken: Top-Songs, Hörzeiten, Skips, Hörquellen, Kalender und mehr. Sie ist ein Nachbau von [your_spotify](https://github.com/Yooooomi/your_spotify), geschrieben in Go mit PostgreSQL, und hat viele zusätzliche Funktionen. Die wichtigste davon: ein **MCP-Server**. Damit kannst du Claude oder ChatGPT sagen:

- „Was habe ich diese Woche am meisten gehört?“
- „Mach mir eine Playlist aus meinen vergessenen Lieblingssongs.“
- „Gib dem aktuellen Song einen Superlike, der geht im Suff richtig ab.“
- „Bau mir ein Wrapped für 2026.“

---

## Funktionen

| Funktion | Was sie macht |
|---|---|
| **Statistiken** | Alle Seiten von your_spotify: Top-Songs, -Artists, -Alben, Hörzeit, Sessions, Vergleich mit anderen Usern |
| **KI-Anbindung (MCP)** | Claude und ChatGPT verbinden sich per OAuth und können Statistiken lesen, Playlists bearbeiten, Songs liken und die Wiedergabe steuern ([Anleitung](docs/mcp.de.md)) |
| **Skip-Tracker** | Prüft alle 10 Sekunden, was gerade läuft, und merkt sich, welche Songs du überspringst. Spotify selbst speichert keine Skips. |
| **Hörquellen** | Speichert, woher ein Song gestartet wurde (Lieblingssongs, Playlist, Album, Suche). Skips zählen pro Quelle. |
| **Superlikes und Kontexte** | Songs beliebig oft liken (eigene Rangliste) und Stimmungen zuordnen, z. B. „Suff / Party“ oder „Autofahren“. Nur in der App gespeichert, Spotify bleibt unverändert. |
| **Playlist-Backup** | Sichert alle 6 Stunden deine Lieblingssongs und Playlists als Versionen. Wiederherstellen und Export möglich. |
| **Aufräumen** | Findet Songs, die du lange nicht gehört, oft übersprungen oder doppelt hast, und verschiebt sie in eine Ablage-Playlist. Mit Rückgängig. |
| **Vergessene Favoriten** | Songs, die du früher oft gehört hast und schon lange nicht mehr |
| **Hör-Kalender** | Heatmap pro Tag mit Serien |
| **Spotify-Top-Listen im Verlauf** | Spotify zeigt nur die aktuellen Top-Listen. Die App speichert sie täglich und zeigt Auf- und Absteiger. |
| **Wrapped** | Eine KI baut dir einen eigenen Jahresrückblick als Website. Du kannst ihn mit einem Link teilen. |
| **Datenexport-Import** | Importiert deinen kompletten Spotify-Verlauf aus dem Datenexport, auch von vor der Installation |

---

## Installation

### Was du brauchst

- Einen Server oder PC, auf dem **Docker** läuft (z. B. Unraid, Synology, ein Linux-Server, ein Raspberry Pi 4/5)
- Einen **Spotify-Account**. Für Play/Pause/Weiter ist Spotify Premium nötig, für Statistiken nicht.
- Für die KI-Anbindung: eine **öffentliche HTTPS-Adresse**, z. B. über einen Reverse Proxy (Nginx Proxy Manager, Caddy, Traefik) oder einen Cloudflare Tunnel. Nur für Statistiken im Heimnetz reicht eine lokale Adresse.

> **Ohne Docker:** Siehe [Installation ohne Docker](docs/install-without-docker.de.md) (aus dem Quellcode bauen, systemd-Dienst).

> **Unraid:** Es gibt eine fertige Vorlage: [`deploy/unraid/yourspotify-mcp.xml`](deploy/unraid/yourspotify-mcp.xml). Mach Schritt 1 und 2, trag dann die Werte aus Schritt 3 in die Felder der Vorlage ein und starte den Container.

### Schritt 1: Spotify-App anlegen

1. Öffne das [Spotify Developer Dashboard](https://developer.spotify.com/dashboard) und melde dich an.
2. Klicke auf **Create app**.
3. Trage bei **Redirect URIs** deine Adresse plus `/api/oauth/spotify/callback` ein, z. B.
   `https://music.example.com/api/oauth/spotify/callback`. Nur für einen schnellen lokalen Test geht auch `http://127.0.0.1:8080/api/oauth/spotify/callback` (Spotify akzeptiert `http://` nur für `127.0.0.1`, nicht für `localhost`).
4. Wähle **Web API** aus und speichere.
5. Öffne die App und notiere dir **Client ID** und **Client Secret** (unter „View client secret“).
6. Spotify-Apps laufen zuerst im Entwicklungsmodus. Trage unter **User Management** jeden Spotify-Account ein, der die App nutzen soll, auch deinen eigenen.

### Schritte 2–4 schnell: Docker Compose (empfohlen)

[`compose.yaml`](compose.yaml) startet alles, was die App braucht: die App und eine PostgreSQL-Datenbank.

```sh
mkdir yourspotify && cd yourspotify
curl -O https://raw.githubusercontent.com/niclas3332/yourspotify-mcp/main/compose.yaml
curl -o .env https://raw.githubusercontent.com/niclas3332/yourspotify-mcp/main/.env.example
```

Öffne `.env` und trag ein:

| Wert | Was rein muss |
|---|---|
| `SPOTIFY_CLIENT_ID`, `SPOTIFY_CLIENT_SECRET` | Aus deiner Spotify-App (Schritt 1) |
| `SESSION_KEY`, `POSTGRES_PASSWORD` | Zwei verschiedene Zufallswerte, jeweils mit `openssl rand -hex 32` erzeugt |
| `BASE_URL` | Die Adresse, unter der du die App öffnest, ohne `/` am Ende. Sie muss zur Redirect-URI aus Schritt 1 passen. |

Dann starten:

```sh
docker compose up -d
```

Fertig, weiter mit [Schritt 5](#schritt-5-anmelden). Später aktualisieren: `docker compose pull && docker compose up -d`.

**Ohne Docker Compose** machst du die Schritte 2–4 von Hand:

### Schritt 2: Datenbank starten

Die App braucht PostgreSQL (Version 16 oder neuer). Wenn du noch keine Datenbank hast:

```sh
docker network create yourspotify

docker run -d --name yourspotify-db --network yourspotify \
  -e POSTGRES_USER=yourspotify \
  -e POSTGRES_PASSWORD=EIN_SICHERES_PASSWORT \
  -e POSTGRES_DB=yourspotify \
  -v yourspotify-db:/var/lib/postgresql \
  --restart unless-stopped \
  postgres:18
```

### Schritt 3: Einstellungen anlegen

Lege eine Datei `yourspotify.env` an (Vorlage: [`.env.example`](.env.example)):

```env
DATABASE_URL=postgres://yourspotify:EIN_SICHERES_PASSWORT@yourspotify-db:5432/yourspotify?sslmode=disable
SPOTIFY_CLIENT_ID=deine_client_id
SPOTIFY_CLIENT_SECRET=dein_client_secret
SESSION_KEY=hier_eine_lange_zufallszeichenkette
BASE_URL=https://music.example.com
TIMEZONE=Europe/Berlin
```

- `SESSION_KEY`: mindestens 32 Zeichen. Eine erzeugst du mit `openssl rand -hex 32`.
- `BASE_URL`: die Adresse, unter der du die App öffnest, **ohne** `/` am Ende. Sie muss zur Redirect-URI aus Schritt 1 passen.

Gib diese Datei niemandem, sie enthält deine Zugangsdaten.

### Schritt 4: App starten

```sh
docker run -d --name yourspotify-mcp --network yourspotify \
  --env-file yourspotify.env \
  -p 8080:8080 \
  --restart unless-stopped \
  ghcr.io/niclas3332/yourspotify-mcp:latest
```

Die Datenbank-Tabellen legt die App beim ersten Start selbst an.

Du willst das Image lieber selbst bauen? Repo klonen und `docker build -f deploy/docker/Dockerfile -t yourspotify-mcp .` ausführen, dann im Befehl oben `yourspotify-mcp` statt `ghcr.io/...` verwenden.

### Schritt 5: Anmelden

1. Öffne `BASE_URL` im Browser (lokal z. B. `http://SERVER-IP:8080`).
2. Klicke auf **Mit Spotify anmelden**.
3. **Der erste Account, der sich anmeldet, wird Admin.** Nur Admins können die KI verbinden.

Ab jetzt sammelt die App alles, was du hörst. Spotify gibt nur die letzten 50 Songs heraus, deshalb füllt sich die Statistik zuerst langsam.

### Schritt 6 (optional): Alten Verlauf importieren

1. Fordere bei Spotify unter [Datenschutzeinstellungen](https://www.spotify.com/account/privacy/) deine Daten an. Am besten den **erweiterten Streaming-Verlauf**, der enthält alles seit Beginn deines Accounts. Das dauert ein paar Tage.
2. Lade die Dateien in der App unter **Einstellungen → Konto** (Bereich Import) hoch.

### Schritt 7 (optional): Claude oder ChatGPT verbinden

Kurz: In Claude unter **Einstellungen → Connectors → Custom Connector hinzufügen** die Adresse `BASE_URL/mcp` eintragen und mit Spotify anmelden. Die genaue Anleitung für Claude, Claude Code und ChatGPT steht in [docs/mcp.de.md](docs/mcp.de.md).

---

## Häufige Probleme

| Problem | Lösung |
|---|---|
| Spotify meldet „INVALID_CLIENT: Invalid redirect URI“ | Die Redirect-URI im Spotify-Dashboard muss genau `BASE_URL` + `/api/oauth/spotify/callback` sein. Auf `http`/`https` und den `/` am Ende achten. |
| Login klappt bei einem zweiten Account nicht | Den Account im Spotify-Dashboard unter **User Management** eintragen. Neue Registrierungen lassen sich außerdem in den Einstellungen der App abschalten. |
| „Kein aktives Gerät“ beim Abspielen | Spotify einmal auf einem Gerät öffnen und kurz etwas abspielen. Play/Pause braucht Spotify Premium. |
| Claude oder ChatGPT erreichen den MCP-Server nicht | `BASE_URL` muss aus dem Internet per HTTPS erreichbar sein, und die Pfade `/mcp`, `/oauth/` und `/.well-known/` müssen unverändert an die App gehen. |
| Statistiken sind fast leer | Normal am Anfang. Alten Verlauf importieren (Schritt 6). |

---

## Weitere Einstellungen

Alle Variablen mit Erklärung stehen in [`.env.example`](.env.example). Die wichtigsten optionalen:

| Variable | Bedeutung |
|---|---|
| `WRAPPED_URL` | Eigene Domain für Wrapped-Seiten (z. B. `https://music-wrapped.example.com`), die auf denselben Container zeigt. Nur damit spielen eingebettete Spotify-Player in Chrome ab. |
| `SKIP_TRACKER` | `false` schaltet den Skip-Tracker ab (Standard: `true`) |
| `PLAYLIST_BACKUP_INTERVAL` | Abstand der Playlist-Backups (Standard: `6h`) |
| `METRICS_TOKEN` | Schaltet `/metrics` für Prometheus frei (Abruf mit `Authorization: Bearer <token>`) |
| `MONGO_URI` | Nur zum Übernehmen der Daten aus einer alten your_spotify-Installation (siehe unten) |

### Von your_spotify umziehen

```sh
docker exec yourspotify-mcp app import-mongo --mongo mongodb://HOST:27017/your_spotify
```

Liest nur aus der alten MongoDB und ändert dort nichts. Mehrfach ausführbar: Vorhandene User und Plays bleiben, fehlende kommen dazu.

---

## Für Entwickler

### Aufbau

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
| `web/` | React-SPA (Vite), wird ins Binary eingebettet |
| `compose.yaml` | Docker-Compose-Setup (App + PostgreSQL) |
| `docs/` | MCP-Anleitung, API der neuen Funktionen, Funktionsinventar des Originals |

### Lokal entwickeln

```sh
docker run -d --name ys-pg -p 54329:5432 -e POSTGRES_USER=dev -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=yourspotify pgvector/pgvector:pg18
go test ./...                      # nutzt pro Test eine eigene Datenbank auf diesem Server
DATABASE_URL=postgres://dev:dev@localhost:54329/yourspotify?sslmode=disable \
SPOTIFY_CLIENT_ID=... SPOTIFY_CLIENT_SECRET=... SESSION_KEY=$(openssl rand -hex 32) \
go run ./cmd/app serve
cd web && npm install && npx vite   # UI mit Proxy auf :8080
```

Prüfungen vor einem Commit stehen in [`AGENTS.md`](AGENTS.md).

### Sicherheit

- Wrapped-Inhalte laufen in einer Sandbox, ohne Zugriff auf App, Cookies oder API.
- Schreibende API-Anfragen von fremden Ursprüngen lehnt der Server mit 403 ab.
- Den MCP-Server können nur Admins verbinden.

### Image

GitHub Actions baut bei jedem Push auf `main` das Image `ghcr.io/niclas3332/yourspotify-mcp:latest`, bei Tags `vX.Y.Z` zusätzlich `:X.Y.Z`.

---

## Lizenz

[GPL-3.0](LICENSE), wie das Original [your_spotify](https://github.com/Yooooomi/your_spotify).
