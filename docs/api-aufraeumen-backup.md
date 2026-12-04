# API: Aufräumen, Playlist-Backup, Vergessene Favoriten, Hör-Kalender

Neue Routen (nicht im Original). Fehler wie überall: `{"code": "...", "message": "..."}`.
Zeitpunkte als ISO-8601 in UTC (`2026-12-04T10:00:00.000Z`), Tage als `YYYY-MM-DD` in der Zeitzone des Users.

Spotify-Fehler:
- `400 SPOTIFY_RELOGIN`: kein gültiger Spotify-Token → „Spotify neu verbinden“.
- `400 MISSING_SCOPES`: dem Token fehlen Rechte (`message` nennt sie) → „Spotify neu verbinden“.
  Gebraucht werden `playlist-read-private playlist-read-collaborative user-library-read user-library-modify playlist-modify-private playlist-modify-public`.

## Gemeinsame Typen

```ts
// Song aus Spotify (Backup/Aufräumen), unabhängig vom Statistik-Katalog
type TrackRef = {
  id: string
  uri: string                      // spotify:track:<id>
  name: string
  artists: { id: string; name: string }[]
  album: { id: string; name: string; image: string | null }  // image = größtes Cover-URL
  duration_ms: number
}

// Eine Quelle/Playlist. id "liked" = Lieblingssongs.
type PlaylistRef = {
  id: string
  name: string                     // "Lieblingssongs" für liked
  image: string | null
  isLiked: boolean
  owner: { id: string; name: string } | null   // null für liked
  trackCount: number
  url: string | null               // open.spotify.com-Link (liked: https://open.spotify.com/collection/tracks)
}
```

## Playlist-Backup

Spotify hat keine Webhooks. Der Server prüft alle `PLAYLIST_BACKUP_INTERVAL` (Standard 6 h) alle Playlists des Users:
Playlists über `snapshot_id`, Lieblingssongs über Anzahl + erste Seite. Nur bei Änderung wird eine neue Version gespeichert.
Songs lesen geht nur bei eigenen oder gemeinsamen Playlists (Spotify-Regel seit 02/2026); gefolgte Playlists haben `readable: false`.
Gelöschte Playlists bleiben mit allen Versionen erhalten (`deleted: true`).

### `GET /api/backups` (Logged)
```ts
{
  running: boolean                 // Sicherung läuft gerade
  lastRunAt: string | null
  nextRunAt: string | null
  missingScopes: string[]          // leer = alles ok
  playlists: (PlaylistRef & {
    readable: boolean
    deleted: boolean
    versions: number               // Anzahl gespeicherter Versionen
    writable: boolean              // User darf die Playlist ändern (eigene, gemeinsame, liked) → "Entfernte wieder hinzufügen" nur dann
    lastCheckedAt: string | null
    lastChangedAt: string | null   // Zeit der neuesten Version
  })[]                             // liked zuerst, dann eigene, dann gefolgte; je nach Name
}
```

### `POST /api/backups/run` (Logged)
Startet eine Sicherung aller Playlists im Hintergrund. `202 {"code": "BACKUP_STARTED"}`; läuft schon eine: `202 {"code": "BACKUP_RUNNING"}`.
Danach `GET /api/backups` pollen, bis `running` false ist.

### `GET /api/backups/{playlistId}` (Logged)
```ts
{
  playlist: /* wie ein Eintrag aus GET /api/backups */
  versions: {
    id: number
    takenAt: string
    name: string                   // Name der Playlist zu dem Zeitpunkt
    trackCount: number
    durationMs: number
    added: number                  // Songs dazugekommen ggü. der Version davor
    removed: number                // Songs entfernt ggü. der Version davor
    first: boolean                 // erste gespeicherte Version (added/removed = 0)
    meta: {                        // Stand der Metadaten zu dem Zeitpunkt; {} bei Versionen von vor 00003
      description?: string; public?: boolean | null; collaborative?: boolean; image?: string | null
      ownerId?: string; ownerName?: string
      otherItems?: { uri?: string; name?: string; type?: string; added_at?: string; added_by?: string }[]
                                   // Einträge, die keine normalen Songs sind (local, episode, removed)
    }                              // eine Version mit added = removed = 0 heißt: nur Name/Beschreibung/Bild/Sichtbarkeit geändert
  }[]                              // neueste zuerst
}
```
404 `NOT_FOUND`, wenn es keine Sicherung gibt.

### `GET /api/backups/{playlistId}/versions/{versionId}` (Logged)
```ts
{
  version: /* wie oben */
  tracks: { position: number; addedAt: string | null; track: TrackRef }[]   // Reihenfolge der Playlist, position 0 = oben
  added: TrackRef[]                // ggü. der Version davor (leer bei first)
  removed: TrackRef[]
}
```

### `POST /api/backups/{playlistId}/versions/{versionId}/restore` (Logged)
Body `{"mode": "new"}`: legt eine neue private Playlist „<Name> (Backup <TT.MM.JJJJ>)“ mit genau den Songs dieser Version an.
Antwort `{"playlist": PlaylistRef}`.

Body `{"mode": "readd"}`: fügt die Songs, die mit dieser Version entfernt wurden (`removed`), wieder zur aktuellen Playlist hinzu
(Lieblingssongs: wieder liken). Songs, die schon drin sind, werden übersprungen. Antwort `{"added": number}`.
Bei gelöschter oder fremder Playlist: 400 `NOT_WRITABLE`.

### `GET /api/backups/{playlistId}/versions/{versionId}/export?format=csv|json` (Logged)
Datei-Download (`Content-Disposition: attachment`). CSV-Spalten: `position,added_at,track,artists,album,duration_ms,uri`.

## Aufräumen

Vor jeder Analyse sichert der Server die Quelle (neue Backup-Version, falls geändert). Aufräumen = Songs in eine Ablage-Playlist
verschieben (erst hinzufügen, dann aus der Quelle entfernen). Jede Aktion wird gespeichert und kann rückgängig gemacht werden.

### `GET /api/cleanup/sources` (Logged)
`PlaylistRef[]`: Lieblingssongs zuerst, dann eigene und gemeinsame Playlists (nur die, die man ändern darf), nach Name.

### `GET /api/cleanup/{sourceId}/tracks` (Logged)
Lädt die Quelle live (Lieblingssongs mit 1000+ Songs dauern einige Sekunden).
```ts
{
  source: PlaylistRef
  tracks: {
    position: number               // 0 = oben
    addedAt: string | null
    track: TrackRef
    plays: number                  // alle Plays dieses Songs (Verlauf, auch Importe)
    playsSinceAdded: number        // Plays seit addedAt
    lastPlayedAt: string | null
    skips: number                  // gemessene Skips (Skip-Tracker), überall
    skipEvents: number             // gemessene Wiedergaben (Skip-Tracker), überall
    contextSkips: number           // nur beim Abspielen aus dieser Quelle
    contextEvents: number
    duplicateOf: number | null     // Position des ersten Vorkommens, wenn der Song doppelt ist
    // Quelle der Plays (gespeichert erst ab contextSince, nur Live-Plays ab dann):
    sourcePlays: number            // Plays, die aus dieser Quelle gestartet wurden
    otherPlays: number             // Plays aus anderen Quellen (andere Playlist, Album, Suche, Einzeltitel)
    otherEvents: number            // Skip-Tracker-Wiedergaben außerhalb dieser Quelle
    otherSkips: number
    historyEvents: number          // Einträge aus dem Spotify-Datenexport (auch < 30 s)
    historySkips: number           // davon übersprungen (skipped oder Weiter-Taste); der Export hat KEINE Quelle → immer über alle Quellen
    likedElsewhere: boolean        // hier >= 2× und in >= der Hälfte übersprungen, woanders >= 2× gehört
    playable: boolean              // false: im Land des Spotify-Accounts nicht abspielbar (Spotify is_playable)
                                   // → Vorschlag „in andere Playlist verschieben“ statt löschen
  }[]
  skipTrackerSince: string | null  // erste gemessene Wiedergabe des Users (vorher keine Skip-Daten)
  contextSince: string | null      // ab hier ist die Quelle der Plays bekannt
}
```

### `POST /api/cleanup/{sourceId}/apply` (Logged)
```ts
// Body
{
  trackIds: string[]               // Spotify-Track-IDs (Duplikate in der Quelle: alle Vorkommen)
  archive: { playlistId: string } | { createName: string } | null   // null = nur entfernen
}
// Antwort
{ actionId: number; archived: number; removed: number; archive: PlaylistRef | null }
```
Neue Ablage-Playlists sind privat. Songs, die schon in der Ablage sind, werden dort nicht doppelt eingefügt.
Fehler: 400 `NOT_WRITABLE` (Quelle/Ablage gehört nicht dem User), 400 `MALFORMED` (leere Liste, Ablage = Quelle).

### `POST /api/cleanup/{sourceId}/dedupe` (Logged)
Body `{"trackIds": string[]}`: jeder Song bleibt genau einmal (an der Position seines ersten Vorkommens). Antwort `{"fixed": number}`.
Nur für Playlists (Lieblingssongs haben keine Duplikate).

### `GET /api/cleanup/actions` (Logged)
```ts
{
  id: number
  createdAt: string
  source: PlaylistRef              // Stand zum Zeitpunkt der Aktion (trackCount = 0)
  archive: PlaylistRef | null
  tracks: TrackRef[]
  undoneAt: string | null
}[]                                // neueste zuerst, max. 50
```

### `POST /api/cleanup/actions/{id}/undo` (Logged)
Fügt die Songs wieder an ihren alten Positionen in die Quelle ein (Lieblingssongs: wieder liken; Spotify setzt dabei das
Hinzufüge-Datum neu, sie landen also oben) und entfernt sie aus der Ablage. Antwort `{"restored": number}`. Schon rückgängig: 400 `ALREADY_UNDONE`.

## Vergessene Favoriten

### `GET /api/rediscover?days=90&minPlays=5&nb=50&offset=0` (LoggedOrGuest)
Songs mit mindestens `minPlays` Plays, aber keinem Play in den letzten `days` Tagen. Sortiert nach Plays.
Grenzen: days 1–3650, minPlays 1–100000, nb 1–100.
Antwort: Array von Einträgen im Format von `GET /api/spotify/top/songs` (`TopSong` in `web/src/api/types.ts`:
`_id, count, duration_ms, track, album, artist, ...`) plus `firstPlayedAt: string` und `lastPlayedAt: string`.
Als Playlist speichern: vorhandene Route `POST /api/spotify/playlist/create` mit `type: "specific"`.

## Hör-Kalender

### `GET /api/calendar?year=2026` (LoggedOrGuest)
```ts
{
  year: number
  timezone: string
  years: number[]                  // Jahre mit Plays, aufsteigend
  days: { date: string; count: number; durationMs: number }[]   // nur Tage mit Plays, im Jahr
  totals: { count: number; durationMs: number; activeDays: number }
  topDay: { date: string; count: number; durationMs: number } | null   // im Jahr, nach count
  longestStreak: { start: string; end: string; days: number } | null   // im Jahr
  longestStreakEver: { start: string; end: string; days: number } | null
  currentStreak: { start: string; end: string; days: number } | null   // endet heute oder gestern
}
```
Ein Tag zählt, wenn mindestens ein Play (nicht auf der Blacklist) darauf fällt.
Tag anklicken → vorhandene `GET /api/spotify/gethistory` mit start/end des Tages.

## Hörquellen („Woher hörst du?“)

Die Quelle eines Plays kommt aus `recently-played` (Feld `context`) oder, wenn das fehlt, vom Skip-Tracker
(Player-Zustand während der Wiedergabe). `recently-played` liefert oft keinen Kontext (z. B. bei Spotify-Mixes),
der Player schon. Gespeichert ab Migration 00003; `contextSince` = erster Play mit bekannter Quelle.
Ältere Plays, Importe und Plays ohne Kontext und ohne Skip-Tracker-Wiedergabe sind „unbekannt“.
Typen: `collection` (Lieblingssongs), `playlist`, `album`, `artist`, `show`, `none` (der Player hatte keinen Kontext: Suche, Einzeltitel, Radio/Autoplay).

```ts
type SourceRef = {
  uri: string                      // "none" für Plays ohne Kontext; "collection" für alle Lieblingssongs-Kontexte
                                   // (spotify:user:<id>:collection und die von manchen Clients genutzte
                                   //  Spotify-Playlist „Liked Songs“ 37i9dQZF…) = eine Quelle
  type: string
  id: string | null                // Playlist-/Album-/Artist-ID
  name: string | null              // "Lieblingssongs" bei collection; null bei none oder unbekannter Playlist
  image: string | null
}
```

### `GET /api/sources?start&end&split=month&nb=30` (LoggedOrGuest)
`split`: day | week | month | year (Zeitachse). start/end wie bei /api/skips (Standard: alles).
```ts
{
  contextSince: string | null
  totals: { plays: number; known: number; unknown: number }
  byType: { type: string; count: number; durationMs: number }[]           // nach count absteigend
  sources: (SourceRef & {
    count: number; durationMs: number
    share: number                  // Anteil an totals.known (0..1)
    events: number; skips: number  // Skip-Tracker-Wiedergaben in dieser Quelle (gleicher Zeitraum)
  })[]                             // Top nb nach count
  timeline: { date: string; counts: Record<string, number> }[]            // date = Periodenbeginn YYYY-MM-DD (Woche beginnt Montag), counts je type
                                   // Perioden ohne Plays fehlen
}
```

### `GET /api/track/{id}/sources` (LoggedOrGuest)
Für die Song-Seite: wo der Song gehört und wo er übersprungen wird.
```ts
{
  contextSince: string | null
  skipTrackerSince: string | null
  unknownPlays: number             // Plays ohne bekannte Quelle
  sources: (SourceRef & { plays: number; events: number; skips: number })[]
  history: {                       // Spotify-Datenexport (streaming_history), alle Zeit
    entries: number; skips: number
    chosen: number; chosenSkips: number      // bewusst gestartet (reason_start clickrow)
    passive: number; passiveSkips: number    // lief automatisch weiter (trackdone, fwdbtn) = „Runterhören“
  }
}
```

### Erweiterung `GET /api/skips`
- `songs[].sources: (SourceRef & { events: number; skips: number })[]`: Wiedergaben/Skips des Songs je Quelle im Zeitraum.
- `historyRange: { first: string; last: string } | null`: Zeitraum des importierten Datenexports (null = kein Export).
- `historyTotals`: wie `history` oben, für den Zeitraum.
- Alle `skipRate` sind Anteile 0..1.
- `history: { trackId, trackName, artistName, skipRate, entries, skips, chosen, chosenSkips, passive, passiveSkips,
  track, album, artist }[]`: Songs mit Skips im Datenexport (auch Plays < 30 s), nb/offset wie `songs`.
  `track/album/artist` sind null, wenn der Song nicht im Katalog ist; dann `trackName`/`artistName` aus dem Export anzeigen.

## Spotify-Top-Listen im Verlauf

Spotify zeigt nur die aktuellen Top-Listen (`/me/top`). Der Server speichert sie einmal am Tag
(Songs und Künstler, je `short_term` ≈ 4 Wochen, `medium_term` ≈ 6 Monate, `long_term` ≈ 1 Jahr).
Ein neuer Schnappschuss entsteht nur, wenn sich die Liste geändert hat; `lastCheckedAt` zeigt, bis wann sie gleich war.
Braucht den Scope `user-top-read`.

### `GET /api/spotify-top?kind=tracks|artists&range=short_term|medium_term|long_term&snapshot=<id>` (LoggedOrGuest)
`snapshot` weglassen = neuester.
```ts
type TopEntry = {
  rank: number                     // 1 = Platz 1
  id: string; uri: string; name: string
  artists: string[]                // nur bei tracks
  image: string | null
  previousRank: number | null      // Platz im Schnappschuss davor; null = neu in der Liste
  bestRank: number                 // bester Platz bis zu diesem Schnappschuss
  firstSeenAt: string              // erster Schnappschuss mit diesem Eintrag
}
{
  kind: string; timeRange: string
  missingScopes: string[]          // nicht leer → „Spotify neu verbinden“
  snapshots: { id: number; takenAt: string; lastCheckedAt: string; count: number }[]   // neueste zuerst
  current: { id: number; takenAt: string; lastCheckedAt: string; count: number } | null // null = noch keiner gespeichert
  entries: TopEntry[]              // Rangfolge
  dropped: TopEntry[]              // im Schnappschuss davor, jetzt nicht mehr (rank = alter Platz)
}
```
404 `NOT_FOUND` bei unbekanntem `snapshot`.

## Track Relinking (abspielbare ID)

Spotify liefert Lieblingssongs und Playlists ohne `market` mit der ID, die in der Liste gespeichert ist. Ist diese
Version im Land des Users nicht abspielbar (z. B. `4VUxfs0iuo9AN9vRDKfTjl`, „Der Song konnte nicht abgespielt
werden“), gibt es mit `market=from_token` eine abspielbare Version (`4xtgEsu86GVlUmWj8bgn90`) und die
gespeicherte ID steht in `linked_from`. Plays aus `recently-played` haben immer die abspielbare ID.

- Backup und Aufräumen laden mit `market=from_token`.
- Backup-Versionen speichern weiter die **gespeicherte** ID (`id`), dazu `play_id`, wenn Spotify umlenkt.
  Dadurch entstehen keine Scheinänderungen in der Versionsgeschichte.
- Aufräumen: `track.id`/`track.uri` sind die **abspielbare** ID; Plays, Skips und Export-Einträge zählen die
  abspielbare und die gespeicherte ID. `apply`/`dedupe` nehmen beide IDs an und schreiben bei Spotify immer
  mit der gespeicherten ID (Entfernen klappt laut Spotify nur mit der Original-URI aus `linked_from`).
- MCP-Tools `liked_songs`/`get_playlist` laden weiter ohne `market` (IDs passen zu `remove_*`).

Die Antwort von `GET /api/cleanup/{id}/tracks` enthält zusätzlich `country` (Land des Spotify-Accounts, z. B. `"PH"`,
oder `null`). Die Verfügbarkeit (`playable`, abspielbare ID) richtet sich nach diesem Land, nicht nach dem Standort.

## Abspielen

`POST /api/spotify/play` `{ "id": "<track id>" }` fragt Spotify mit `market=from_token` nach der im Account-Land
abspielbaren Version und spielt diese (auch für Songs, die nicht im Katalog der App stehen). Nicht abspielbar →
400 mit `code: "NOT_PLAYABLE"`. `{ "id": "<artist id>", "type": "artist" }` spielt einen Künstler.

## Hörquelle im Detail

`GET /api/sources/detail?uri=<uri aus /api/sources>&start&end&split=day|week|month|year&nb=1..500` (Standard 100)

```ts
{
  source: { uri, type, id, name, image, count, durationMs, share, events, skips } // wie in /api/sources
  contextSince: string | null
  firstPlayedAt: string | null, lastPlayedAt: string | null   // im Zeitraum
  tracks: number                                              // verschiedene Songs aus der Quelle
  timeline: { date: string, count: number }[]
  hours: number[]                                             // 24 Werte, Plays je Stunde (Zeitzone des Users)
  songs: SourceSong[]        // meistgehört zuerst, auch Songs, die nur der Skip-Tracker gemessen hat
  mostSkipped: SourceSong[]  // ab 2 Wiedergaben, höchste Skip-Quote zuerst (max. 20)
  artists: { artist: LightArtist, plays: number }[]           // Top 10
}
SourceSong = { track, album, artist (light docs oder null), trackId, plays, events, skips, lastPlayedAt }
```

