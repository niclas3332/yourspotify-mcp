// Response types of the REST API (/api). Shapes follow your_spotify
// (apps/client/src/services/apis/api.ts and apps/server/src/database/queries),
// plus the new endpoints (skips, MCP connections, user.missingScopes).

export type Timesplit = "all" | "hour" | "day" | "week" | "month" | "year";

export type CollaborativeMode = "average" | "minima";

export type DarkMode = "follow" | "dark" | "light";

export type MetricUsed = "number" | "duration";

export interface SpotifyImage {
  url: string;
  height: number | null;
  width: number | null;
}

export interface Artist {
  id: string;
  name: string;
  images: SpotifyImage[];
  genres: string[];
  _id?: string;
  uri?: string;
  external_urls?: Record<string, string>;
}

export interface Album {
  id: string;
  name: string;
  /** Artist ids. */
  artists: string[];
  images: SpotifyImage[];
  _id?: string;
  album_type?: string;
  release_date?: string;
  release_date_precision?: string;
  genres?: string[];
  uri?: string;
}

export interface Track {
  id: string;
  name: string;
  /** Album id. */
  album: string;
  /** Artist ids. */
  artists: string[];
  duration_ms: number;
  _id?: string;
  explicit?: boolean;
  uri?: string;
  track_number?: number;
  disc_number?: number;
  popularity?: number;
}

export type TrackWithAlbum = Omit<Track, "album"> & { album: Album };

export type TrackWithFullArtistAlbum = Track & {
  full_album: Album;
  full_artists: Artist[];
};

export type AlbumWithFullArtist = Album & { full_artists: Artist[] };

/** One play ("info" in your_spotify). */
export interface TrackInfo {
  _id?: string;
  owner?: string;
  id: string;
  played_at: string;
  durationMs: number;
  albumId: string;
  primaryArtistId: string;
  artistIds?: string[];
}

export type HistoryItem = TrackInfo & { track: TrackWithFullArtistAlbum };

/** Date bucket key of grouped stats. Missing for timeSplit "all" (null). */
export interface DateId {
  year: number;
  month?: number;
  day?: number;
  week?: number;
  hour?: number;
}

export interface UserSettings {
  historyLine: boolean;
  preferredStatsPeriod: string;
  nbElements: number;
  metricUsed: MetricUsed;
  darkMode: DarkMode;
  blacklistedArtists: string[] | null;
  timezone?: string | null;
  dateFormat: string;
  /** New: undefined = on. */
  skipTracking?: boolean;
}

export interface User {
  _id: string;
  id: string;
  username: string;
  admin: boolean;
  spotifyId: string;
  expiresIn: number | null;
  lastTimestamp: number | null;
  settings: UserSettings;
  publicToken: string | null;
  firstListenedAt: string | null;
  /** New, only for the logged-in owner (not for guests). */
  missingScopes?: string[];
  /** New, only for the logged-in owner (not for guests). */
  hasSpotifyToken?: boolean;
}

export type MeResponse =
  | {
      status: true;
      user: User;
      guest?: boolean;
      viewedBy?: { id: string; username: string };
    }
  | { status: false };

export interface GlobalPreferences {
  allowRegistrations: boolean;
  allowAffinity: boolean;
}

export interface Account {
  id: string;
  username: string;
  admin: boolean;
  firstListenedAt: string | null;
}

export interface SpotifyMe {
  id: string;
  email?: string;
  product?: string;
  display_name?: string;
  country?: string;
  images?: SpotifyImage[];
}

export interface VersionResponse {
  update: boolean;
  version: string;
}

// ---------- grouped stats ----------

export interface SongsPerItem {
  _id: DateId | null;
  count: number;
  differents: number;
}

export interface TimePerItem {
  _id: DateId | null;
  count: number;
}

export interface FeatRatioItem {
  _id: DateId | null;
  average: number;
  count: number;
  totalPeople: number;
  "1"?: number;
  "2"?: number;
  "3"?: number;
  "4"?: number;
  "5"?: number;
}

export interface AlbumDateRatioItem {
  _id: DateId | null;
  count: number;
  totalYear: number;
}

export interface DifferentArtistsPerItem {
  _id: DateId | null;
  artists: Artist[];
  counts: number[];
  differents: number;
}

export interface MostListenedArtistItem {
  _id: DateId | null;
  artists: Artist[];
  counts: number[];
}

export interface HourOfDayItem {
  /** Hour of day 0–23. */
  _id: number;
  count: number;
}

export interface TopBase {
  count: number;
  duration_ms: number;
  total_count: number;
  total_duration_ms: number;
}

export interface TopSong extends TopBase {
  track: Track;
  album: Album;
  artist: Artist;
}

export interface TopArtist extends TopBase {
  artist: Artist;
  differents: number;
}

export interface TopAlbum extends TopBase {
  album: Album;
  artist: Artist;
}

export interface HourRepartitionItem<T> {
  hour: number;
  total: number;
  items: { itemId: string; total: number }[];
  full_items: Record<string, T>;
}

export interface Session {
  sessionLength: number;
  distanceToLast: { distance: { subtract: number; info: TrackInfo }[] };
  full_tracks: Record<string, Track>;
}

export type CollaborativeSong = {
  track: Track;
  album: Album;
  artist: Artist;
} & Record<string, unknown>;
export type CollaborativeAlbum = { album: Album; artist: Artist } & Record<
  string,
  unknown
>;
export type CollaborativeArtist = { artist: Artist } & Record<string, unknown>;

export interface Playlist {
  id: string;
  name: string;
  images: SpotifyImage[] | null;
}

export type PlaylistContext =
  | { type: "top"; nb: number; interval: { start: number; end: number } }
  | {
      type: "affinity";
      nb: number;
      interval: { start: number; end: number };
      userIds: string[];
      mode: CollaborativeMode;
    }
  | { type: "specific"; songIds: string[] }
  | { type: "top-artist"; nb: number; artistId: string };

// ---------- artist / album / track pages ----------

export interface NeverListened {
  code: "NEVER_LISTENED";
}

export interface BestPeriod {
  _id: DateId;
  count: number;
  total: number;
}

export interface ArtistStats {
  artist: Artist;
  bestPeriod: BestPeriod[];
  firstLast: {
    first: TrackInfo & { track: TrackWithAlbum };
    last: TrackInfo & { track: TrackWithAlbum };
  };
  mostListened: { _id?: string; count: number; track: TrackWithAlbum }[];
  albumMostListened: { _id?: string; count: number; album: Album }[];
  total: { count: number; differents?: number };
  dayRepartition: { _id: number; count: number; duration: number }[];
}

export interface AlbumStats {
  album: Album;
  artists: Artist[];
  tracks: { _id?: string; track: Track; count: number }[];
  firstLast: {
    first: TrackInfo & { track: TrackWithAlbum };
    last: TrackInfo & { track: TrackWithAlbum };
  };
}

export interface TrackStats {
  track: Track;
  artist: Artist;
  album: Album;
  bestPeriod: BestPeriod[];
  firstLast: { first: TrackInfo; last: TrackInfo };
  recentHistory: TrackInfo[];
  total: { count: number };
}

export interface RankResponse {
  index: number;
  isMax: boolean;
  isMin: boolean;
  results: { id: string; count: number }[];
}

export interface SearchResponse {
  artists: Artist[];
  tracks: TrackWithFullArtistAlbum[];
  albums: AlbumWithFullArtist[];
}

// ---------- imports ----------

export type ImportStatus =
  "progress" | "success" | "failure" | "failure-removed";
export type ImportType = "privacy" | "full-privacy";

export interface ImporterState {
  _id: string;
  createdAt: string;
  updatedAt?: string;
  user?: string;
  type: ImportType;
  current: number;
  total: number;
  status: ImportStatus;
}

// ---------- new: skips ----------

export interface LightTrack {
  id: string;
  name: string;
  artists: string[];
  album: string;
  duration_ms: number;
}

export interface LightAlbum {
  id: string;
  name: string;
  artists: string[];
  images: SpotifyImage[];
}

export interface LightArtist {
  id: string;
  name: string;
  images: SpotifyImage[];
  genres: string[];
}

export interface SkipSong {
  /** null when the track/album/artist document is missing (LEFT JOIN on the server) */
  track: LightTrack | null;
  album: LightAlbum | null;
  artist: LightArtist | null;
  plays: number;
  skips: number;
  /** 0–1 */
  skipRate: number;
  avgListenedMs: number;
  /** 0–1 */
  avgListenedRatio: number;
  lastSkippedAt: string | null;
  /** New: playbacks/skips of the song per source in the interval. */
  sources?: (SourceRef & { events: number; skips: number })[];
}

export interface EstimatedSkip {
  /** null when the track/album/artist document is missing (LEFT JOIN on the server) */
  track: LightTrack | null;
  album: LightAlbum | null;
  artist: LightArtist | null;
  plays: number;
  earlyEnds: number;
  /** 0–1 */
  rate: number;
}

export interface SkipsResponse {
  trackedSince: string | null;
  totals: { events: number; skips: number };
  songs: SkipSong[];
  estimated: EstimatedSkip[];
  /** New: range of the imported data export (null = no export). */
  historyRange?: { first: string; last: string } | null;
  historyTotals?: HistorySkipStats | null;
  history?: HistorySkipSong[];
}

/** Spotify data export (streaming_history), also plays < 30 s. */
export interface HistorySkipStats {
  entries: number;
  skips: number;
  /** started on purpose (reason_start clickrow) */
  chosen: number;
  chosenSkips: number;
  /** ran on by itself (trackdone, fwdbtn) = "Runterhören" */
  passive: number;
  passiveSkips: number;
}

export interface HistorySkipSong extends HistorySkipStats {
  trackId: string;
  trackName: string;
  artistName: string;
  /** 0–1 */
  skipRate: number;
  /** null when the song is not in the catalogue: use trackName/artistName */
  track: LightTrack | null;
  album: LightAlbum | null;
  artist: LightArtist | null;
}

// ---------- new: Aufräumen, Playlist-Backup (docs/api-aufraeumen-backup.md) ----------

/** Song from Spotify (backup/cleanup), independent of the stats catalogue. */
export interface TrackRef {
  id: string;
  /** spotify:track:<id> */
  uri: string;
  name: string;
  artists: { id: string; name: string }[];
  /** image = largest cover URL */
  album: { id: string; name: string; image: string | null };
  duration_ms: number;
}

/** A source/playlist. id "liked" = Lieblingssongs. */
export interface PlaylistRef {
  id: string;
  name: string;
  image: string | null;
  isLiked: boolean;
  /** null for liked */
  owner: { id: string; name: string } | null;
  trackCount: number;
  url: string | null;
}

export type BackupPlaylist = PlaylistRef & {
  readable: boolean;
  /** user may change the playlist (own, shared, liked) */
  writable: boolean;
  deleted: boolean;
  versions: number;
  lastCheckedAt: string | null;
  lastChangedAt: string | null;
};

export interface BackupsResponse {
  running: boolean;
  lastRunAt: string | null;
  nextRunAt: string | null;
  /** empty = all fine */
  missingScopes: string[];
  /** liked first, then own, then followed; each by name */
  playlists: BackupPlaylist[];
}

export interface BackupVersion {
  id: number;
  takenAt: string;
  name: string;
  trackCount: number;
  durationMs: number;
  added: number;
  removed: number;
  first: boolean;
  /** Metadata at that time; {} for versions before migration 00003. */
  meta: BackupMeta;
}

export interface BackupMeta {
  description?: string;
  public?: boolean | null;
  collaborative?: boolean;
  image?: string | null;
  ownerId?: string;
  ownerName?: string;
  /** entries that are no normal songs (local, episode, removed) */
  otherItems?: {
    uri?: string;
    name?: string;
    type?: string;
    added_at?: string;
    added_by?: string;
  }[];
}

export interface BackupDetail {
  playlist: BackupPlaylist;
  /** newest first */
  versions: BackupVersion[];
}

export interface BackupVersionDetail {
  version: BackupVersion;
  tracks: { position: number; addedAt: string | null; track: TrackRef }[];
  added: TrackRef[];
  removed: TrackRef[];
}

export type RestoreMode = "new" | "readd";

export interface CleanupTrack {
  /** 0 = top */
  position: number;
  addedAt: string | null;
  track: TrackRef;
  plays: number;
  playsSinceAdded: number;
  lastPlayedAt: string | null;
  skips: number;
  skipEvents: number;
  contextSkips: number;
  contextEvents: number;
  /** Position of the first occurrence when the song is a duplicate. */
  duplicateOf: number | null;
  // Source of the plays (stored only since contextSince, live plays only):
  /** plays started from this source */
  sourcePlays: number;
  /** plays from other sources (other playlist, album, search, single track) */
  otherPlays: number;
  /** skip tracker playbacks outside this source */
  otherEvents: number;
  otherSkips: number;
  /** entries of the Spotify data export (also < 30 s) */
  historyEvents: number;
  /** of those skipped */
  historySkips: number;
  /** skipped here (>= 2× and >= half), but played elsewhere >= 2× → move to another playlist instead of deleting */
  likedElsewhere: boolean;
  /** false: Spotify says the song is not playable in the account's country, not even as another version */
  playable: boolean;
}

export interface CleanupTracksResponse {
  source: PlaylistRef;
  tracks: CleanupTrack[];
  skipTrackerSince: string | null;
  /** from here on the source of plays is known */
  contextSince: string | null;
  /** country of the Spotify account (ISO code, e.g. "PH"); availability depends on it */
  country: string | null;
}

export type CleanupArchive =
  { playlistId: string } | { createName: string } | null;

export interface CleanupApplyResult {
  actionId: number;
  archived: number;
  removed: number;
  archive: PlaylistRef | null;
}

export interface CleanupAction {
  id: number;
  createdAt: string;
  /** state at the time of the action (trackCount = 0) */
  source: PlaylistRef;
  archive: PlaylistRef | null;
  tracks: TrackRef[];
  undoneAt: string | null;
}

// ---------- new: Vergessene Favoriten, Hör-Kalender ----------

export type RediscoverSong = TopSong & {
  firstPlayedAt: string;
  lastPlayedAt: string;
};

export interface CalendarDay {
  /** YYYY-MM-DD in the user's time zone */
  date: string;
  count: number;
  durationMs: number;
}

export interface Streak {
  start: string;
  end: string;
  days: number;
}

export interface CalendarResponse {
  year: number;
  timezone: string;
  /** years with plays, ascending */
  years: number[];
  /** only days with plays, in the year */
  days: CalendarDay[];
  totals: { count: number; durationMs: number; activeDays: number };
  topDay: CalendarDay | null;
  longestStreak: Streak | null;
  longestStreakEver: Streak | null;
  /** ends today or yesterday */
  currentStreak: Streak | null;
}

// ---------- new: Hörquellen ----------

/** Source (context) a play was started from. */
export interface SourceRef {
  /** "none" for plays without context */
  uri: string;
  /** collection | playlist | album | artist | show | none */
  type: string;
  id: string | null;
  /** "Lieblingssongs" for collection; null for none or an unknown playlist */
  name: string | null;
  image: string | null;
}

export type SourceSplit = "day" | "week" | "month" | "year";

/** One song played from a source (GET /api/sources/detail). */
export interface SourceSong {
  /** null when the document is missing in the catalog */
  track: LightTrack | null;
  album: LightAlbum | null;
  artist: LightArtist | null;
  trackId: string;
  /** plays (>= 30 s) started from this source */
  plays: number;
  /** skip tracker playbacks in this source */
  events: number;
  skips: number;
  lastPlayedAt: string | null;
}

export interface SourceDetailResponse {
  source: SourceRef & {
    count: number;
    durationMs: number;
    share: number;
    events: number;
    skips: number;
  };
  contextSince: string | null;
  firstPlayedAt: string | null;
  lastPlayedAt: string | null;
  /** different songs played from the source */
  tracks: number;
  timeline: { date: string; count: number }[];
  /** plays per hour of day, 24 entries (user's timezone) */
  hours: number[];
  /** most played first, also songs only measured by the skip tracker */
  songs: SourceSong[];
  /** at least 2 playbacks, highest skip rate first */
  mostSkipped: SourceSong[];
  artists: { artist: LightArtist; plays: number }[];
}

export interface SourcesResponse {
  contextSince: string | null;
  totals: { plays: number; known: number; unknown: number };
  /** by count, descending */
  byType: { type: string; count: number; durationMs: number }[];
  sources: (SourceRef & {
    count: number;
    durationMs: number;
    /** share of totals.known (0–1) */
    share: number;
    events: number;
    skips: number;
  })[];
  /** date = start of the period (YYYY-MM-DD), counts per type */
  timeline: { date: string; counts: Record<string, number> }[];
}

export interface TrackSourcesResponse {
  contextSince: string | null;
  skipTrackerSince: string | null;
  unknownPlays: number;
  sources: (SourceRef & { plays: number; events: number; skips: number })[];
  history: HistorySkipStats;
}

// ---------- new: Spotify top lists over time ----------

export type SpotifyTopKind = "tracks" | "artists";
export type SpotifyTopRange = "short_term" | "medium_term" | "long_term";

export interface SpotifyTopEntry {
  /** 1 = first place */
  rank: number;
  id: string;
  uri: string;
  name: string;
  /** only for tracks */
  artists: { id: string; name: string }[];
  image: string | null;
  /** rank in the snapshot before; null = new in the list */
  previousRank: number | null;
  /** best rank up to this snapshot */
  bestRank: number;
  /** first snapshot with this entry */
  firstSeenAt: string;
}

export interface SpotifyTopSnapshot {
  id: number;
  takenAt: string;
  /** the list was unchanged until here */
  lastCheckedAt: string;
  count: number;
}

export interface SpotifyTopResponse {
  kind: string;
  timeRange: string;
  /** not empty → "Spotify neu verbinden" */
  missingScopes: string[];
  /** newest first */
  snapshots: SpotifyTopSnapshot[];
  /** null = nothing saved yet */
  current: SpotifyTopSnapshot | null;
  entries: SpotifyTopEntry[];
  /** in the snapshot before, not any more (rank = old rank) */
  dropped: SpotifyTopEntry[];
}

// ---------- new: MCP ----------

export interface McpConnection {
  id: string;
  clientName: string;
  redirectHost: string;
  createdAt: string;
  lastUsedAt: string | null;
}

// ---------- new: API keys for other programs (/api/api-keys) ----------

export interface ApiKey {
  id: number;
  name: string;
  /** First characters of the key (the key itself is only shown once). */
  prefix: string;
  createdAt: string;
  lastUsedAt: string | null;
}

export interface CreatedApiKey {
  key: string;
  apiKey: ApiKey;
}

// ---------- new: Wrapped (AI-made pages, /api/wrapped) ----------

export interface WrappedEntry {
  id: string;
  title: string;
  summary: string;
  /** YYYY-MM-DD */
  periodFrom: string | null;
  /** YYYY-MM-DD */
  periodTo: string | null;
  coverUrl: string;
  /** MCP client name or "ZIP-Upload" */
  createdBy: string;
  shared: boolean;
  shareUrl?: string;
  fileCount: number;
  sizeBytes: number;
  createdAt: string;
  updatedAt: string;
}

export interface WrappedFile {
  path: string;
  contentType: string;
  size: number;
}

export interface WrappedDetail extends WrappedEntry {
  /** Sandboxed content (signed, valid for 24 hours). */
  viewUrl: string;
  files: WrappedFile[];
}

// ---------- new: superlikes and song contexts (local, not in Spotify) ----------

/** Track with its number of superlikes (count 0 in a context list). */
export interface SuperlikeItem {
  track_id: string;
  count: number;
  /** Latest superlike, or when the song was added to the context. */
  last_liked_at: string;
  name: string;
  uri: string;
  /** Superlikes per source in the period ("Web-UI", MCP client name, "" = unknown); ranking only. */
  sources?: { source: string; count: number }[];
}

/** Local context (mood, situation); count = number of songs (0 per song). */
export interface TrackContextItem {
  id: string;
  name: string;
  count: number;
}

export interface TrackLocal {
  superlikes: number;
  contexts: TrackContextItem[];
}
