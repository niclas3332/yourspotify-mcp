[Deutsch](api-keys.de.md) | **English**

# Read playlists with an API key

Other programs (for example a music downloader) can read your backed up playlists and Liked Songs. They use an API key instead of a login.

## Create a key

1. Open **Settings → API keys**.
2. Enter a name (e.g. the name of the program) and click **Create**.
3. Copy the key (`ysk_…`). It is shown only once.

You can revoke a key at any time in the same tab. Programs that use it get `401` from then on.

## What a key can do

- Read the list of your backed up playlists and the tracks of their newest version.
- Start a new backup.

Nothing else: no statistics, no changes on Spotify, no settings. The data is the state of the last backup (every `PLAYLIST_BACKUP_INTERVAL`, default 6 hours), not a live request to Spotify.

Since 02/2026 Spotify only returns the tracks of playlists you own or collaborate on. Followed playlists are listed with `readable: false` and have no tracks.

## Requests

Send the key in every request:

```
Authorization: Bearer ysk_…
```

Errors are JSON `{"code": "...", "message": "..."}`. Times are ISO 8601 in UTC.

### `GET /api/ext/v1/playlists`

All backed up playlists, Liked Songs (`id: "liked"`) first.

```ts
{
  id: string                     // playlist id, "liked" for the Liked Songs
  name: string
  image: string | null
  isLiked: boolean
  owner: { id: string; name: string } | null
  trackCount: number
  url: string | null             // open.spotify.com link
  readable: boolean              // false: tracks cannot be read (followed playlist)
  deleted: boolean               // no longer in your library (versions are kept)
  versions: number
  writable: boolean
  lastCheckedAt: string | null
  lastChangedAt: string | null
  latestVersionId: number | null // changes with every new version; null = no version stored
}[]
```

Tip: store `latestVersionId` and load the tracks only when it changed.

### `GET /api/ext/v1/playlists/{id}`

Tracks of the newest version. `404 NOT_FOUND` when there is no stored version.

```ts
{
  playlist: /* entry as in the list above */
  versionId: number
  takenAt: string
  tracks: {
    position: number             // 0 = top
    addedAt: string | null
    id: string                   // Spotify track id as stored in the playlist
    playId?: string              // id playable in your country, when Spotify relinks the track
    uri: string
    name: string
    artists: { id: string; name: string }[]
    album: { id: string; name: string; image: string | null }
    duration_ms: number
    isrc?: string                // International Standard Recording Code, when Spotify sends it
  }[]
}
```

### `POST /api/ext/v1/backups/run`

Starts a backup of all your playlists in the background. Answer `202 {"code": "BACKUP_STARTED"}`, or `{"code": "BACKUP_RUNNING"}` when one is already running. Afterwards poll `GET /api/ext/v1/playlists` until `lastCheckedAt` is newer. `400 SPOTIFY_RELOGIN` or `400 MISSING_SCOPES`: log in to the app with Spotify again.

## Example

```sh
curl -H "Authorization: Bearer ysk_…" https://music.example.com/api/ext/v1/playlists/liked
```
