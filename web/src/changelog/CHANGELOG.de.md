# Versionshinweise

Neueste Version zuerst. Jedes Release hat auch eine Seite auf [GitHub](https://github.com/niclas3332/YourSpotify-extended/releases).

## v1.3.0 · 14.12.2026

### Neu: API-Keys

- Andere Programme (z. B. ein Musik-Downloader) können deine gesicherten Playlists und Lieblingssongs mit einem API-Key lesen. Keys erstellen und widerrufen unter **Einstellungen → API-Keys**.
- Lese-API unter `/api/ext/v1`: Liste der Playlists, Songs der neuesten Version, Sicherung starten ([Anleitung](https://github.com/niclas3332/YourSpotify-extended/blob/main/docs/api-keys.de.md)).
- Playlist-Backups speichern jetzt auch den ISRC jedes Songs. Bei der ersten Sicherung nach dem Update werden alle Playlists noch einmal geladen; dabei entstehen keine neuen Versionen.

### Neu: Optionale Telemetrie

- `TELEMETRY=true` sendet einmal am Tag einen anonymen Nutzungs-Ping (siehe README). Aus, wenn die Variable fehlt.

### Update

Migration `00009_api_keys` läuft beim Start. Keine neuen Pflicht-Einstellungen.

## v1.2.0 · 06.12.2026

### Neu: Englisch und Deutsch

- Die Web-Oberfläche gibt es auf Englisch und Deutsch. Umschalten unter **Einstellungen → Konto**; Standard ist die Browsersprache.
- Server-Seiten (OAuth-Freigabe, geteilte Wrapped-Seite) folgen der Browsersprache; ohne Angabe sind sie Englisch.
- Texte, die die App auf Spotify schreibt (Ablage-Playlists, wiederhergestellte Backups, Export-Dateinamen), folgen der UI-Sprache.
- README und MCP-Anleitung auf Englisch, mit deutscher Fassung (`README.de.md`, `docs/mcp.de.md`).

### Neu: Superlikes und Kontexte

- Songs beliebig oft liken (eigene Rangliste) und Stimmungen oder Situationen zuordnen, z. B. „Party“ oder „Autofahren“. Nur in der App gespeichert, Spotify bleibt unverändert.
- MCP-Tools: `superlike_track`, `remove_superlike`, `get_superlikes`, `add_track_context`, `remove_track_context`, `get_track_contexts`, `get_tracks_by_context`.
- Seite **Superlikes** mit Cover und Play-Knopf, Rückgängig und der Quelle jedes Superlikes (ChatGPT, Claude, Web-UI).

### Neu: Installation

- [`compose.yaml`](https://github.com/niclas3332/YourSpotify-extended/blob/main/compose.yaml): App und PostgreSQL mit einem `docker compose up -d`.
- [Installation ohne Docker](https://github.com/niclas3332/YourSpotify-extended/blob/main/docs/install-without-docker.de.md) (aus dem Quellcode bauen, systemd-Dienst).
- Unraid-Vorlage für Community Applications.
- README für Einsteiger mit Screenshots; häufige Probleme und Entwickler-Infos in eigenen Dateien.

### Neu: Versionshinweise in der App

- Klick auf die Versionsnummer unten in der Seitenleiste zeigt diese Versionshinweise.
- Builds zwischen zwei Releases zeigen das letzte Release plus die Zahl der Änderungen seitdem (z. B. `v1.2.0+2`) statt eines Commit-Hashs.

### Behoben

- Die Superlikes-Liste läuft auf dem Handy nicht mehr über den Rand.

### Update

Die Migrationen `00006_superlikes_contexts` und `00007_superlike_source` laufen beim Start. Keine neuen Pflicht-Einstellungen.

## v1.1.0 · 04.12.2026

### Neu: Wrapped

- Eine KI baut über MCP (`save_wrapped`) einen eigenen Musik-Rückblick als Website (HTML, JS, CSS, SVG, Bilder) und legt ihn in der App ab. Mit `id` lässt sich ein Wrapped ersetzen, der Link bleibt gleich. Dazu `list_wrapped` und `get_wrapped`.
- Statistik-Tools liefern jetzt `image_url` (Albumcover bzw. Künstlerfoto).
- Seite **Wrapped** mit Karten und ZIP-Upload, Detailseite mit Vollbild, Ersetzen per ZIP und Löschen, Hinweis auf der Startseite.
- Teilen: eigener öffentlicher Link pro Wrapped (`/w/<token>`), an- und abschaltbar, mit Vorschau-Tags für Messenger.

### Sicherheit

- Wrapped-Inhalte laufen in einer Sandbox auf eigener Domain (`WRAPPED_URL`), ohne Zugriff auf App, Cookies oder API. Eingebettete Spotify-Player spielen dort ab.
- Schreibende API-Anfragen von fremden Ursprüngen werden mit 403 abgelehnt.

### Update

Neue Variable `WRAPPED_URL` (z. B. `https://music-wrapped.example.com`), die Domain muss auf denselben Container zeigen. Migration `00005_wrapped` läuft beim Start.

## v1.0.0 · 04.12.2026

Erste Version des your_spotify-Nachbaus in Go.

- Alle Statistiken und Seiten von your_spotify, Daten aus MongoDB übernommen
- MCP-Server mit OAuth für Claude und ChatGPT (Statistiken, Playlists, Lieblingssongs, Wiedergabe)
- Skip-Tracker, Hörquellen mit Detailseite, Spotify-Top-Listen im Zeitverlauf
- Playlist-Backups und Aufräumen (inkl. Track-Relinking und Verfügbarkeit im Land des Accounts)
- `/metrics` für Prometheus
