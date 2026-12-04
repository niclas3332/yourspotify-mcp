# your_spotify – Funktionsinventar (Referenz für den Nachbau)

Quelle: github.com/Yooooomi/your_spotify, Commit `fdd81ef` (2026-07-10), Server v1.20.1.
`S/` = `apps/server/src/`, `C/` = `apps/client/src/`.

Wichtig für den Nachbau:
- `listened_to` liefert nur die Anzahl des ersten Tages, nicht die Summe.
- 429-Retries in der Spotify-HTTP-Queue schlagen vermutlich alle fehl.
- Alle Spotify-Aufrufe aller User laufen durch eine serielle Queue.
- `infos.owner` hat keinen Index.
- `durationMs` = volle Songlänge, nie die echte gehörte Zeit.
- Importe speichern das Ende des Plays als `played_at`.
- Suche baut einen Regex aus ungefilterter Eingabe.
- Affinity prüft keine Zustimmung.

---

## 1. Server-API

Router in `S/app.ts`: `/`, `/oauth`, `/spotify`, `/global`, `/artist`, `/album`, `/track`, `/search`, Importer- und Metrics-Router auf `/`.
- CORS: Standard = Origin von `CLIENT_ENDPOINT`; `CORS` = Komma-Liste; Credentials erlaubt.
- Header: `Content-Security-Policy: default-src 'none'…`, `X-Content-Type-Options: nosniff`.
- Fehler: `YourSpotifyError.type` → MALFORMED 400, UNAUTHORIZED 401, FORBIDDEN 403, NOT_FOUND 404, CONFLICT 409, sonst 500.

Auth-Middleware (`S/tools/middleware.ts`):

| Name | Verhalten |
|---|---|
| `logged` | JWT-Cookie `token` nötig. Query-Token wird ignoriert. |
| `isLoggedOrGuest` | Erst `?token=<publicToken>` (User per `publicToken`), dann Cookie. Ohne beides: 401 `NOT_LOGGED`. |
| `optionalLoggedOrGuest` | Wie oben, `user` darf null sein. |
| `admin` | `user.admin`, sonst 403 `NOT_ADMIN`. |
| `affinityAllowed` | `globalPreferences.allowAffinity`, sonst 401 `AFFINITY_NOT_ALLOWED`. |

`validate()` erlaubt in jedem Schema einen optionalen `token`-Key. Unbekannte Keys werden verworfen.

**Filter `basicMatch`** (`S/database/queries/statsTools.ts`): `{owner, blacklistedBy: {$exists: 0}, played_at: {$gt: start, $lt: end}}` – beide Grenzen exklusiv.

**Datums-Gruppierung** (`getGroupByDateProjection`): `$year`, `$month`, `$dayOfMonth`, `$week`, `$hour` von `played_at` in `user.settings.timezone`, sonst env `TIMEZONE`, sonst `Europe/Paris`.

| timeSplit | Gruppen-Key |
|---|---|
| `all` | `_id: null` |
| `year` | `{year}` |
| `month` | `{year, month}` |
| `week` | `{year, week}` (Mongo `$week`, Woche beginnt Sonntag) |
| `day` | `{year, month, day}` (Standard) |
| `hour` | `{year, month, day, hour}` |

Ergebnisse aufsteigend nach den Keys sortiert.

**Metrik (`metricUsed`)**:
- `getTrackSumType`: `number` → Summe 1; `duration` → Summe `durationMs`. Unbekannt → 1.
- `getTrackSortType`: `number` → sortiert nach `count`, `duration` → nach `duration_ms`. Unbekannt → `duration_ms`.

### Allgemein, User, Admin (`S/routes/index.ts`, `S/routes/global.ts`)

| Methode, Pfad | Auth | Verhalten |
|---|---|---|
| GET `/` | public | "Hello !" |
| POST `/logout` | public | löscht Cookie `token` |
| POST `/settings` | logged | Body optional: `historyLine` ("true"/"false"), `preferredStatsPeriod` (day/week/month/year), `nbElements` (5–50), `metricUsed` (number/duration), `darkMode` (follow/dark/light), `timezone` (string/null), `dateFormat` (string/null). `null` → `$unset settings.X`. |
| GET `/me` | optional guest | `{status: true, user}` oder `{status: false}`. User ohne `tracks`, `accessToken`, `refreshToken` (enthält `publicToken`, settings, `expiresIn`, `lastTimestamp`, `spotifyId`, `admin`, `firstListenedAt`). Gast mit Public-Token bekommt das Dokument des Besitzers. |
| POST `/generate-public-token` | logged | uuid v4 → `publicToken`, Rückgabe des Tokens. |
| POST `/delete-public-token` | logged | `publicToken` = null. |
| GET `/accounts` | guest | `[{id, username, admin, firstListenedAt}]` aller User. |
| PUT `/admin/:id` | admin | Body `{status}`. 400 `CANNOT_HAVE_ZERO_ADMIN`, wenn < 2 Admins und `status` false. |
| DELETE `/account/:id` | admin | Löscht alle infos des Users, den User, dann verwaiste tracks/albums/artists. |
| PUT `/rename` | logged | `{newName}`, 2–64 Zeichen. |
| GET `/version` | public | `{update, version}` (Vergleich mit neuestem GitHub-Release). |
| GET `/global/preferences` | public | globalpreferences-Dokument. |
| POST `/global/preferences` | admin | `{allowRegistrations?, allowAffinity?}`. |

### Stats unter `/spotify` (`S/routes/spotify.ts`, `S/database/queries/stats.ts`)

Wenn nicht anders angegeben: `isLoggedOrGuest`, Query `start` (Pflicht), `end` (Standard jetzt), Collection `infos`.

- **`gethistory`**: `number` (Pflicht, max 20), `offset` (Pflicht), `start`+`end` optional (nur wenn beide). Match owner, nicht geblacklistet, optional Zeitraum → sort `played_at` desc → lookup `tracks` → skip/limit → `track.full_album`, `track.full_artists`.
- **`listened_to`**: `getSongsPer` mit timeSplit=day, gibt `{count: result[0].count}` zurück (**Bug**: nur erster Tag). Client nutzt es nicht.
- **`most_listened`** (timeSplit): gruppiert (Bucket, Track), zählt Plays (immer count). Sort count desc, id asc. Pro Bucket Top `nbElements`. Lookup tracks + albums (`track.album`). `[{_id, tracks, counts}]`. Nur Benchmarks.
- **`most_listened_artist`** (timeSplit): (Bucket, `primaryArtistId`), Summe Metrik. Sort desc, id asc. Top `nbElements` pro Bucket. Lookup artists. `[{_id, artists, counts}]`.
- **`best_artists_per`**: gleich wie `most_listened_artist`. Client nutzt es nicht.
- **`songs_per`**: pro Bucket `count` = Plays, `differents` = verschiedene Track-IDs.
- **`time_per`**: pro Bucket `count` = Summe `durationMs` (immer Dauer).
- **`album_date_ratio`**: (Bucket, albumId) als `plays`, lookup albums. Pro Bucket `totalYear = Σ(plays × int(release_date.split('-')[0])) / Σplays`, `count` = Σplays.
- **`feat_ratio`**: `artistsSize = size(artistIds)`. Pro Bucket Keys `"1"`–`"5"` = Plays mit genau so vielen Artists, `totalPeople` = Σ artistsSize, `count`, `average = totalPeople / count`.
- **`different_artists_per`**: (Bucket, Artist), count, sort desc, lookup artist. Pro Bucket `artists` (alle), `differents` = verschiedene Primary-Artists, `counts`.
- **`time_per_hour_of_day`** (ohne timeSplit): nach Stunde (User-TZ), Summe Metrik, sortiert nach Stunde. `[{_id: hour, count}]`.
- **`top/songs|artists|albums`** (`getBest`): `nb` (1–30, Pflicht), `offset` (≥0, Standard 0). Gruppiert nach `id` / `albumId` / `primaryArtistId`: `duration_ms` = Σ durationMs, `count`, `trackId`/`albumId`/`primaryArtistId` = `$first` (beliebig), `differents` = verschiedene Tracks. `$facet`: `infos` sort Metrik desc, `_id` asc, skip, limit; `computations`: `total_duration_ms`, `total_count` über den ganzen Zeitraum. Light-Lookups `track` (id, name, artists, album, images, duration_ms), `album` (id, name, artists, images), `artist` (id, name, images, genres). Client: Prozent = count/total_count bzw. duration_ms/total_duration_ms, Rang = Index + 1.
- **`top/hour-repartition/songs|albums|artists`**: (Stunde, Item), count, sort total desc. Pro Stunde `items` = Top 20 `{itemId, total}`, `total` = alle Plays der Stunde, `full_items` = Map id → Objekt. `[{hour, total, items, full_items}]`.
- **`top/sessions`**: Lücke **10 min**. `subtract = played_at − (prev.played_at + prev.durationMs)`, erste Zeile = threshold + 1, `subtract > threshold` → neue Session. `sessionLength = last.played_at − first.played_at`. Top 5 nach Länge: `{sessionLength, distanceToLast: {distance: [{subtract, info}]}, full_tracks: {id → track}}`.
- **`collaborative/top/songs|albums|artists`** (logged + affinityAllowed; `S/database/queries/collaborative.ts`): `otherIds[]` (≥1), `mode` (`average`|`minima`), start, end. User = Aufrufer + otherIds. 1) Match aller User im Zeitraum, ohne Blacklist. 2) pro Play Flag pro User. 3) `total_<uid>` = Plays des Users. 4) Gruppieren nach Item (Track; Album über tracks-Lookup; Artist = `track.artists[0]`), `<uid>` = Plays des Users. 5) `percent_<uid> = <uid>/total_<uid>`. 6) `average_percents` = Mittel, `minima` = Minimum. 7) Sort nach Modus desc, Limit 50. Immer count. Division durch 0, wenn ein User 0 Plays hat.
- **POST `play`** (logged): `{id}` → `PUT /me/player/play {uris: [uri]}`. Client prüft `NO_ACTIVE_DEVICE` / `PREMIUM_REQUIRED`.
- **GET `playlists`** (logged): `/me/playlists?limit=50` alle Seiten, nur `owner.id == spotifyId`.
- **POST `playlist/create`** (logged): `playlistId?`, `name?`, `sortKey` (ungenutzt), Union `type`: `top` (`interval{start,end}`, `nb`; Tracks aus getBest), `affinity` (`interval`, `nb`, `userIds`, `mode`), `specific` (`songIds`), `top-artist` (`nb`, `artistId`). 400 ohne `playlistId` und `name`. Mit `playlistId`: Tracks in 100er-Blöcken anhängen, sonst neue Playlist `{name, public: true}`. 204.

### Artist, Album, Track, Suche (alle ohne Blacklist-/Zeitfilter, all-time)
- GET `/artist|album|track/:ids` (Komma-Liste): 404 wenn leer.
- GET `/artist/:id/stats`: `firstLast` (erster/letzter Play mit Track+Album), `mostListened` (Top 10 Tracks nach count), `albumMostListened` (Top 10 Alben), `bestPeriod` (Top 2 Monate nach count, `total` = alle Plays des Artists), `total {count, differents}`, `dayRepartition` (pro Stunde `{count, duration}`, duration = Σ `tracks.duration_ms`). `{code: "NEVER_LISTENED"}` ohne Plays.
- GET `/album/:id/stats`: `{album, artists, firstLast, tracks: [{_id, count, track}]}` nach count desc.
- GET `/track/:id/stats`: `{track, artist (erster), album, bestPeriod (Top 2 Monate), firstLast, recentHistory (letzte 10), total {count}}`. `NEVER_LISTENED` bei 0.
- GET `/{artist|album|track}/:id/rank`: all-time, count, ohne Blacklist. Sort count desc, id asc. `index` (0-basiert, −1), `isMax`, `isMin`, `results` = 3 ab `max(index−1, 0)`.
- GET `/search/:query`, `/artist/search/:query` (3–64 Zeichen): case-insensitive auf `name` über die **ganze DB**; Tracks mit `full_album`/`full_artists`, Alben mit `full_artists`.
- POST `/artist/blacklist/:id`: `$push settings.blacklistedArtists`, `blacklistedBy: "artist"` auf allen infos des Users mit `track.artists[0] == id`.
- POST `/artist/unblacklist/:id`: Gegenteil.

### Importer-Routen (`S/routes/importer.ts`)
- POST `/import/privacy`, `/import/full-privacy` (logged, nicht wenn schon ein Import läuft): Multipart-Feld `imports`, max. 50 Dateien à 20 MB. Antwort `{code: IMPORT_STARTED}` oder 400 `IMPORT_INIT_FAILED` / `ALREADY_IMPORTING`.
- POST `/import/retry` `{existingStateId}` (nur Status `failure`), DELETE `/import/clean/:id`, GET `/imports` (neueste zuerst).

---

## 2. Hintergrund-Jobs

**recently-played-Polling** (`S/spotify/looper.ts`, `S/spotify/dbTools.ts`):
- Endlosschleife: alle User nacheinander, dann **120 s** warten.
- Pro User: ohne `accessToken` überspringen. `GET /me/player/recently-played?after=<lastTimestamp − 2h ms>`, `next` folgen. `lastTimestamp = now` direkt nach dem Abruf. Fehlende Tracks/Alben/Artists einzeln nachladen und global speichern (album/artists als ID-Strings). Duplikat = gleicher owner + Track innerhalb ±30 s → überspringen. Info = `{played_at, durationMs: track.duration_ms, albumId, primaryArtistId: artists[0], artistIds, id}`, `blacklistedBy: "artist"` wenn `artists[0]` geblacklistet. Items ohne Artists überspringen. `firstListenedAt` aktualisieren.
- Neue User starten mit `lastTimestamp` = jetzt − 24 h.
- Token-Refresh vor jedem Aufruf, wenn `now > expiresIn − 120 s`. Rotierter Refresh-Token wird ignoriert.
- 429: Retry nach `Retry-After` (Standard 1 s), max. 5 Versuche (im Original kaputt).
- Startup: laufende Importe → `failure`; leere `blacklistedBy` entfernen; Duplikate (gleicher Track innerhalb 30 s) löschen.

**Importer** (`S/tools/importers/*`):
- Gemeinsam: Plays < 30 s überspringen. Duplikat = gleicher Track ±60 s in der DB **oder irgendein** Item im aktuellen Batch innerhalb 60 s. `durationMs` = volle Songlänge. Keine Blacklist-Prüfung. Fortschritt `current` pro 20er-Batch, Retry ab `current`.

| | privacy | full-privacy |
|---|---|---|
| Dateien | `StreamingHistory*.json` | `Streaming_History_Audio*.json` |
| Felder | `{endTime: "YYYY-MM-DD HH:mm", artistName, trackName, msPlayed}` | `{ts, ms_played, spotify_track_uri, master_metadata_track_name, master_metadata_album_artist_name}` |
| Extra | – | Einträge ohne URI/Name/Artist überspringen (Podcasts) |
| Zuordnung | `GET /search?q=track:<t> artist:<a>&type=track&limit=10` (je 100 Zeichen, ohne Diakritika), erster Treffer; Fallback Text vor `( ) [ ]`, `'` → Leerzeichen | ID = `uri.split(":")[2]`, Tracks nachladen |
| `played_at` | `new Date(endTime + "Z")` (UTC) | `new Date(ts)` |

---

## 3. MongoDB-Schema

- `users`: `username`, `admin`, `spotifyId` (unique), `expiresIn` (epoch ms), `accessToken`, `refreshToken`, `lastTimestamp` (epoch ms), `tracks` (ObjectId[]), `settings` {`historyLine`, `preferredStatsPeriod`, `nbElements` (10), `metricUsed` (number|duration), `darkMode` (follow|dark|light), `blacklistedArtists` (string[]), `timezone?`, `dateFormat` ("default" oder Locale)}, `lastImport`, `publicToken` (Index), `firstListenedAt`.
- `infos`: `owner` (ObjectId), `id` (Track), `albumId`, `primaryArtistId`, `artistIds`, `durationMs`, `played_at`, `blacklistedBy?` (["artist"]).
- `tracks`: Spotify-Track, `album` = Album-ID, `artists` = Artist-IDs, `id` unique, `name`, `duration_ms`, `disc_number`, `track_number`, `explicit`, `external_urls`, `href`, `is_local`, `preview_url`, `type`, `uri`, `popularity`, `available_markets`, `external_ids`.
- `albums`: `album_type`, `artists` (IDs), `copyrights`, `external_urls`, `genres`, `href`, `id` unique, `images`, `name`, `release_date`, `release_date_precision`, `type`, `uri`.
- `artists`: `external_urls`, `genres`, `href`, `id` unique, `images`, `name`, `type`, `uri`.
- `importerstates`: `type`, `total`, `current`, `metadata` (Dateipfade), `user`, `status` (progress|success|failure|failure-removed), `createdAt`/`updatedAt`.
- `globalpreferences`: `{allowRegistrations, allowAffinity}`.
- `privatedatas`: `{jwtPrivateKey}` (32 Byte base64url).

---

## 4. Auth und Administration

- GET `/oauth/spotify`: `state` in Cookie `oauth`, Redirect zu Spotify. Scopes `user-read-private user-read-email user-read-recently-played user-modify-playback-state playlist-modify-private playlist-modify-public`, `redirect_uri = ${API_ENDPOINT}/oauth/spotify/callback`.
- Callback: State prüfen, Code tauschen, `/me`, User per `spotifyId` finden oder anlegen (nur wenn `allowRegistrations`, sonst Redirect `/registrations-disabled`; erster User = Admin). Tokens speichern, JWT-Cookie, Redirect zum Client.
- JWT HS256 `{userId}`, Key `privatedatas.jwtPrivateKey`, Gültigkeit `COOKIE_VALIDITY_MS` (Standard 1h), Cookie `token` httpOnly, sameSite strict.
- GET `/oauth/spotify/me`: Spotify-`/me` (id, email, product).
- Public-Token: Gast darf alle `isLoggedOrGuest`-Routen (Stats, History, Tops, Sessions, Artist/Album/Track, Rang, Suche, `/me`, `/accounts`), keine `logged`-Routen.
- Admin: Admin-Status setzen (mind. 1 Admin), User löschen, `allowRegistrations`, `allowAffinity`.

---

## 5. Client-UI (`C/App.tsx`, `C/services/apis/api.ts`)

- axios mit Credentials, hängt `token=<publicToken>` an; 401 → `/login`.
- **Intervall-Auswahl**: Heute (Standard, hour), Diese Woche (day), Dieser Monat (day), Dieses Jahr (month), Alles (ab `firstListenedAt`), Eigener Zeitraum. timeSplit aus Zeitraum: ≤ 2 Tage hour, ≤ 60 Tage day, ≤ 800 Tage month, sonst year. URL-Parameter `gname` bzw. `gtype`/`gstart`/`gend`.
- **Sidebar**: Home, Longest sessions, All stats, Top songs/artists/albums, Affinity (wenn erlaubt und kein Gast), „Seite teilen“ (URL + Intervall + `?token`), Settings, Logout, Suche (Cmd/Ctrl+K, ≥ 3 Zeichen), Version. Gast-Banner.
- **Home**: Songs gehört (`songs_per` all, aktuelle vs. vorherige gleich lange Periode, count/differents, % Änderung), Zeit gehört (`time_per` all, Minuten, %), Artists gehört (`different_artists_per` all, %), Zeitverlauf-Liniendiagramm (`time_per` mit timeSplit, fehlende Buckets = 0), Bester Artist (`top/artists` nb=1), Tagesverteilung (`time_per_hour_of_day`, % pro Stunde), Bester Song (`top/songs` nb=1), History (`gethistory`, Infinite Scroll 20, „Intervall folgen“, Mehrfachauswahl, Rechtsklick „Zur Playlist“).
- **All stats**: Beste Artists (Balken, Artist-Bilder), Tagesverteilung, Artist-Verteilung (gestapelte 100 %-Fläche aus `most_listened_artist`), Beste Artists/Alben/Tracks pro Stunde (gestapelte Balken, Auswahl), Linien: Songs gehört, Zeit gehört, verschiedene Artists, durchschnittliches Album-Erscheinungsjahr, durchschnittliche Feats pro Song.
- **Top songs/artists/albums**: Infinite Scroll 20, Spalten Rang, Cover + Play, Titel/Artist, Album, Dauer, count (+ %), Gesamtzeit (+ %), Optionen; Artists mit Genres; „Playlist erstellen“ (type `top`, Standard 50).
- **Longest sessions**: Akkordeon je Session: Start, Dauer (erstes bis letztes `played_at` + `durationMs`), Anzahl Songs, Trackliste.
- **Affinity**: User wählen, Modus (Minima Standard / Average), Typ, Intervall (Standard Diese Woche); Ergebnis mit Rang und „Most enjoyed by“; „Playlist erstellen“ (type `affinity`).
- **Artist-Seite**: Blacklist-Menü, Rang (3 Nachbarn), Songs gehört, erster/letzter Play, Top 2 Monate, Tagesverteilung, meistgehörte Tracks (Playlist `top-artist` nb 10), meistgehörte Alben.
- **Album-Seite**: Rang, Kontext (Artists, Gesamtdauer, Anzahl Tracks), erster/letzter, meistgehörte Tracks.
- **Song-Seite**: Rang, Kontext, Anzahl gehört, erster/letzter, Top 2 Monate, zuletzt gespielt (10).
- **Settings**: Account (ID, Name, allowRegistrations, Umbenennen, verknüpftes Spotify-Konto, Dark Mode, Spotify neu verbinden, Import mit Fortschritt alle 2 s + Historie mit Retry/Clean, Public Token), Statistik (Blacklist, Zeitzone, Datumsformat, Metrik count/duration), Admin (Admin-Status, User löschen, Registrierungen, Affinity).
- Weitere: `/login`, `/logout`, `/registrations-disabled`, `/benchmarks`. Playlist-Dialog: neue Playlist oder bestehende, Anzahl 10/25/50/100/eigene.

Metrik-Nutzung: `metricUsed` → Top-Listen, `most_listened_artist`, `best_artists_per`, `time_per_hour_of_day`. Immer count: `most_listened`, hour-repartition, rank, affinity. Immer Dauer: `time_per`.

---

## 6. `/metrics` des Originals
Basic Auth (`PROMETHEUS_USERNAME`/`PROMETHEUS_PASSWORD`). Node-Standardmetriken + `http_requests_total`, `http_request_duration_nanoseconds`, `imports_total`, `ingested_tracks_total`, `ingested_albums_total`, `ingested_artists_total`.
