**Deutsch** | [English](api-keys.md)

# Playlists mit einem API-Key lesen

Andere Programme (zum Beispiel ein Musik-Downloader) können deine gesicherten Playlists und Lieblingssongs lesen. Sie nutzen dafür einen API-Key statt eines Logins.

## Key erstellen

1. **Einstellungen → API-Keys** öffnen.
2. Einen Namen eingeben (z. B. den Namen des Programms) und auf **Erstellen** klicken.
3. Den Key (`ysk_…`) kopieren. Er wird nur einmal angezeigt.

Im selben Tab kannst du einen Key jederzeit widerrufen. Programme, die ihn nutzen, bekommen danach `401`.

## Was ein Key darf

- Die Liste deiner gesicherten Playlists und die Songs ihrer neuesten Version lesen.
- Eine neue Sicherung starten.

Sonst nichts: keine Statistiken, keine Änderungen bei Spotify, keine Einstellungen. Die Daten sind der Stand der letzten Sicherung (alle `PLAYLIST_BACKUP_INTERVAL`, Standard 6 Stunden), keine Live-Abfrage bei Spotify.

Seit 02/2026 liefert Spotify nur Songs aus Playlists, die dir gehören oder an denen du mitarbeitest. Gefolgte Playlists stehen mit `readable: false` in der Liste und haben keine Songs.

## Anfragen

Den Key in jeder Anfrage mitschicken:

```
Authorization: Bearer ysk_…
```

Fehler kommen als JSON `{"code": "...", "message": "..."}`. Zeiten sind ISO 8601 in UTC.

### `GET /api/ext/v1/playlists`

Alle gesicherten Playlists, Lieblingssongs (`id: "liked"`) zuerst. Felder siehe [englische Fassung](api-keys.md#get-apiextv1playlists). Wichtig: `latestVersionId` ändert sich mit jeder neuen Version (`null` = keine Version gespeichert). Songs nur neu laden, wenn sich der Wert geändert hat.

### `GET /api/ext/v1/playlists/{id}`

Songs der neuesten Version mit `position`, `addedAt`, `id`, `playId` (abspielbare ID bei Relinking), `uri`, `name`, `artists`, `album`, `duration_ms` und `isrc` (wenn Spotify ihn liefert). `404 NOT_FOUND`, wenn keine Version gespeichert ist.

### `POST /api/ext/v1/backups/run`

Startet eine Sicherung aller Playlists im Hintergrund. Antwort `202 {"code": "BACKUP_STARTED"}` oder `{"code": "BACKUP_RUNNING"}`, wenn schon eine läuft. Danach `GET /api/ext/v1/playlists` abfragen, bis `lastCheckedAt` neuer ist. `400 SPOTIFY_RELOGIN` oder `400 MISSING_SCOPES`: in der App neu mit Spotify anmelden.

## Beispiel

```sh
curl -H "Authorization: Bearer ysk_…" https://music.example.com/api/ext/v1/playlists/liked
```
