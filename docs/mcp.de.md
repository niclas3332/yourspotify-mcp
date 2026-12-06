**Deutsch** | [English](mcp.md)

# MCP-Server: Claude und ChatGPT verbinden

Die App bietet unter `<BASE_URL>/mcp` einen MCP-Server (Streamable HTTP) an.
Claude und ChatGPT verbinden sich als "Remote Connector" per OAuth 2.1.
Nur **Admin-User** können einen Client verbinden und den MCP-Server benutzen.

## Voraussetzungen

- `BASE_URL` ist die öffentliche HTTPS-Adresse ohne Slash am Ende, z. B.
  `https://music.example.com`. Alle OAuth-Adressen werden daraus gebaut.
- Claude und ChatGPT müssen die Adresse aus dem Internet erreichen (Reverse
  Proxy oder Tunnel). Der Pfad `/mcp` und alle Pfade unter `/.well-known/`
  und `/oauth/` müssen unverändert an die App gehen.
- Der Spotify-Login muss funktionieren (die Freigabe läuft über den normalen
  Login mit Spotify).

## Claude (claude.ai / Claude Desktop)

1. Einstellungen → Connectors → "Custom Connector hinzufügen".
2. URL: `https://music.example.com/mcp`, Name frei wählbar. Client-ID und
   Secret leer lassen (Claude registriert sich selbst, RFC 7591).
3. "Verbinden" → Login mit Spotify (falls nicht angemeldet) → Seite
   "MCP-Client verbinden" → **Erlauben**.

## Claude Code

```sh
claude mcp add --transport http yourspotify https://music.example.com/mcp
```

Danach in Claude Code `/mcp` aufrufen und die Anmeldung im Browser bestätigen.
Claude Code nutzt eine Redirect-URI auf `http://localhost:<port>`; das ist erlaubt.

## ChatGPT

1. Einstellungen → Apps & Connectors → Erweitert → Entwicklermodus einschalten.
2. "Connector erstellen": URL `https://music.example.com/mcp`,
   Authentifizierung "OAuth". Client-ID und Secret leer lassen (dynamische
   Registrierung).
3. Anmelden → Spotify-Login → **Erlauben**.

## Verbindungen verwalten

- In der Web-UI unter Einstellungen (API: `GET /api/mcp/connections`,
  `DELETE /api/mcp/connections/{id}`). Widerrufen löscht alle Tokens der
  Verbindung sofort.
- Access-Token gilt 1 Stunde, Refresh-Token 90 Tage (wird bei jeder
  Erneuerung ersetzt). Wird ein altes Refresh-Token noch einmal benutzt, wird
  die ganze Verbindung widerrufen; der Client muss sich dann neu verbinden.
- Verliert ein User den Admin-Status, werden seine Tokens mit 403 abgelehnt.

## Technische Details

| Endpunkt | Zweck |
|---|---|
| `GET /.well-known/oauth-protected-resource` und `.../oauth-protected-resource/mcp` | Protected Resource Metadata (RFC 9728) |
| `GET /.well-known/oauth-authorization-server` (auch `/.well-known/openid-configuration`, `.../oauth-authorization-server/mcp`) | Authorization Server Metadata (RFC 8414) |
| `POST /oauth/register` | Dynamische Client-Registrierung (RFC 7591), offen für alle |
| `GET/POST /oauth/authorize` | Login, Admin-Prüfung, Zustimmungsseite; nur `response_type=code` mit PKCE S256 |
| `POST /oauth/token` | `authorization_code` und `refresh_token` |
| `POST /oauth/revoke` | Token widerrufen (RFC 7009) |
| `POST /mcp` | MCP (Streamable HTTP, zustandslos, JSON-Antworten), Bearer-Token nötig |

- Ohne gültiges Token antwortet `/mcp` mit 401 und
  `WWW-Authenticate: Bearer resource_metadata="<BASE_URL>/.well-known/oauth-protected-resource/mcp", scope="mcp"`.
- Einziger Scope: `mcp`. Tokens sind zufällige Strings; in der Datenbank steht
  nur ein HMAC-SHA256 mit `SESSION_KEY`.
- Der Server ist zustandslos (kein `Mcp-Session-Id`): funktioniert hinter
  Proxies, mit mehreren Instanzen und über Neustarts hinweg. `GET /mcp`
  antwortet mit 405 (kein Server-Stream nötig).
- CORS ist für `/.well-known/*`, `/oauth/token`, `/oauth/register`,
  `/oauth/revoke` und `/mcp` für alle Origins offen (ohne Cookies), damit
  Browser-Clients wie MCP Inspector funktionieren.
- Metriken: `yourspotify_mcp_tool_calls_total{tool,result}`,
  `yourspotify_mcp_tool_duration_seconds{tool}`,
  `yourspotify_oauth_tokens_issued_total{grant_type}`.

## Tools

Zeiträume der Statistik-Tools: `period` = `today`, `week` (ab Montag),
`month`, `year`, `all`, `last7`, `last30`, `last365` oder `from`/`to`
(`YYYY-MM-DD`, inklusive, Zeitzone des Users). Standard: `last30`.
Geblacklistete Artists zählen nie mit. Ein Play wird gespeichert, wenn ein
Track mindestens 30 s lief; `played_at` ist das Ende des Plays. "minutes" sind
Summen der vollen Tracklängen.

### Statistik (nur lesend, eigene Datenbank)

| Tool | Inhalt |
|---|---|
| `listening_summary` | Plays, Minuten, verschiedene Tracks/Artists/Alben, Top 5 je Typ, Vergleich mit dem vorherigen gleich langen Zeitraum |
| `top_tracks` | Meistgehörte Tracks (Metrik `count` oder `duration`, `limit` ≤ 100, `offset`) |
| `top_artists` | Meistgehörte Artists (nach Haupt-Artist) |
| `top_albums` | Meistgehörte Alben |
| `listening_history` | Letzte Plays, Filter Zeitraum (Standard `all`), Artist, Track, `limit` ≤ 200 |
| `track_stats` | Ein Track: Plays, erster/letzter Play, beste Monate, Plays pro Stunde, Rang, letzte Plays |
| `artist_stats` | Ein Artist: wie oben plus Top-Tracks und Top-Alben, Plays inkl. Features |
| `album_stats` | Ein Album: wie oben plus Tracks des Albums mit Plays |
| `time_patterns` | Plays/Minuten pro Stunde und Wochentag, optional Zeitachse pro Tag/Woche/Monat |
| `sessions` | Längste Hör-Sessions (neue Session bei > 10 min Pause), optional mit Trackliste |
| `skip_report` | Gemessene Skips aus dem Skip-Tracker (erst ab dessen Start) und geschätzte vorzeitige Enden aus den Plays, getrennt ausgewiesen |
| `rediscover` | Früher oft gehörte Tracks, die seit N Tagen (Standard 90) nicht mehr liefen |
| `search_my_library` | Gehörte Tracks/Artists/Alben nach Namen suchen (liefert IDs für die `*_stats`-Tools) |
| `listening_sources` | Woher gehört wird (Lieblingssongs, Playlists, Alben, Suche); mit `track_id` Plays und Skips eines Songs pro Quelle plus Skips aus dem Datenexport |
| `spotify_top_history` | Spotifys eigene Top-Songs/-Künstler im Verlauf (täglich gespeichert): Platz, Vorplatz, bester Platz, Neueinsteiger, Rausgefallene |

### Wrapped

| Tool | Inhalt |
|---|---|
| `save_wrapped` | Wrapped anlegen oder mit `id` ersetzen (Link bleibt gleich): Titel, Zusammenfassung, Zeitraum, Titelbild, Dateien (`text` oder `base64`, max. 200 Dateien, 15 MB). `index.html` ist Pflicht. |
| `list_wrapped` | Alle Wrapped des Users |
| `get_wrapped` | Ein Wrapped mit Dateiliste, optional mit Inhalt der Textdateien |

Löschen geht nur in der Web-UI. Die Statistik-Tools liefern `image_url`
(Albumcover bzw. Künstlerfoto, ca. 300 px) für die Gestaltung.

### Superlikes und Kontexte (eigene Datenbank, ändern Spotify nicht)

| Tool | Inhalt |
|---|---|
| `superlike_track` | Einen Superlike vergeben (beliebig oft pro Song, jeder mit Zeitstempel) |
| `remove_superlike` | Den neuesten Superlike eines Songs zurücknehmen |
| `get_superlikes` | Rangliste nach Anzahl Superlikes im Zeitraum (Standard `last30`, `limit` 1–100) |
| `add_track_context` | Song einem Kontext zuordnen (z. B. „Suff / Party“); der Kontext wird bei Bedarf angelegt |
| `remove_track_context` | Zuordnung entfernen |
| `get_track_contexts` | Mit `track`: Kontexte des Songs; ohne: alle Kontexte mit Anzahl Songs |
| `get_tracks_by_context` | Songs eines Kontexts mit URIs (für Playlist oder Warteschlange) |

Jeder Superlike speichert seine Quelle: den Namen des MCP-Clients (z. B.
„Claude“, „ChatGPT“) oder „Web-UI“. `get_superlikes` liefert die Anzahl pro
Quelle in `sources`. Ohne `track` nehmen die Tools den gerade laufenden Song (Podcast-Folgen werden
abgelehnt). Gespeichert wird die abspielbare Track-ID. Kontextnamen werden ohne
Groß-/Kleinschreibung und ohne Leerzeichen am Rand verglichen. In der Web-UI:
Karte „Superlikes & Kontexte“ auf der Songseite und Seite „Superlikes“ (Cover
mit Play, Quellen, neuesten Superlike zurücknehmen).

### Spotify (über die Spotify-API des Users)

| Tool | Inhalt |
|---|---|
| `search` | Spotify-Katalog durchsuchen (track/artist/album/playlist, bis 50 Treffer pro Typ) |
| `list_playlists` | Eigene und gefolgte Playlists |
| `get_playlist` | Playlist-Details und Einträge mit Position |
| `create_playlist` | Neue Playlist (standardmäßig privat), optional mit Tracks |
| `update_playlist` | Name, Beschreibung, öffentlich ändern (nur eigene Playlists) |
| `add_to_playlist` | Tracks hinzufügen (eigene oder kollaborative Playlists) |
| `remove_from_playlist` | Tracks entfernen (destruktiv) |
| `reorder_playlist` | Einträge verschieben |
| `liked_songs` | Lieblingssongs lesen |
| `save_tracks` | Zu Lieblingssongs hinzufügen |
| `remove_saved_tracks` | Aus Lieblingssongs entfernen (destruktiv) |
| `now_playing` | Aktuelle Wiedergabe |
| `devices` | Verfügbare Geräte |
| `play`, `pause`, `next`, `previous` | Wiedergabe steuern (Spotify Premium nötig) |
| `queue_add` | Track in die Warteschlange |

Fehler kommen als Tool-Fehler mit klarer Meldung zurück, z. B. kein aktives
Gerät, Premium nötig, Spotify-Login abgelaufen (dann in der Web-UI neu mit
Spotify anmelden) oder fehlende Spotify-Berechtigung (dann in der Web-UI
Spotify neu verbinden).
