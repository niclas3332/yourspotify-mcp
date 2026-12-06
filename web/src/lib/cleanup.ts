// Filter, reason, sort and size logic of the cleanup page (/cleanup).
// All filtering happens on the client on the rows of GET /api/cleanup/{id}/tracks.
import type { CleanupArchive, CleanupTrack } from "@/api/types";
import i18n, { currentLanguage } from "@/i18n";
import { formatRatio, numberLocale } from "./format";

const DAY_MS = 24 * 60 * 60 * 1000;

/** 320 kbit/s ÷ 8 = 40 kB per second ("sehr hohe Qualität" in Spotify). */
export const BYTES_PER_SECOND = 40_000;

export interface CleanupFilters {
  /** any = a song matches one active filter, all = it matches every active filter */
  mode: "any" | "all";
  notPlayed: boolean;
  notPlayedDays: number;
  neverSinceAdded: boolean;
  skipped: boolean;
  /** percent 0–100 */
  skipRate: number;
  skipMinPlays: number;
  /** true = contextSkips/contextEvents (played from this source), false = all skips */
  skipOnlySource: boolean;
  /** also count historySkips/historyEvents from the Spotify data export (all sources) */
  skipIncludeHistory: boolean;
  /** skipped here, but played elsewhere (server flag likedElsewhere) */
  likedElsewhere: boolean;
  /** not playable in the country of the Spotify account (server flag playable = false) */
  unavailable: boolean;
  /** only for playlists (liked songs have no duplicates) */
  duplicates: boolean;
  protectNew: boolean;
  protectDays: number;
}

export const DEFAULT_FILTERS: CleanupFilters = {
  mode: "any",
  notPlayed: true,
  notPlayedDays: 180,
  neverSinceAdded: false,
  skipped: false,
  skipRate: 50,
  skipMinPlays: 3,
  skipOnlySource: true,
  skipIncludeHistory: false,
  likedElsewhere: false,
  unavailable: false,
  duplicates: false,
  protectNew: true,
  protectDays: 30,
};

export type ReasonKind =
  | "notPlayed"
  | "neverSinceAdded"
  | "skipped"
  | "likedElsewhere"
  | "unavailable"
  | "duplicate";

export interface Reason {
  kind: ReasonKind;
  label: string;
}

export interface EvaluatedTrack {
  item: CleanupTrack;
  reasons: Reason[];
  /** added within the protection window */
  protected: boolean;
  match: boolean;
  /**
   * Song is liked elsewhere, but the "Woanders gern gehört" filter is off:
   * the table still shows the chip, so a skip filter never selects it silently.
   */
  elsewhereNote: boolean;
}

function time(iso: string | null): number | null {
  if (!iso) return null;
  const t = new Date(iso).getTime();
  return Number.isNaN(t) ? null : t;
}

/** "seit 12 Tagen", "seit 8 Monaten", "seit 3 Jahren" */
export function agoLabel(days: number): string {
  if (days < 60) return i18n.t("cleanup:reasons.agoDays", { count: days });
  if (days < 730) {
    const months = Math.floor(days / 30);
    return i18n.t("cleanup:reasons.agoMonths", { n: months });
  }
  return i18n.t("cleanup:reasons.agoYears", { n: Math.floor(days / 365) });
}

/** Skips and measured plays for the chosen scope (optionally plus the data export). */
export function skipNumbers(
  t: CleanupTrack,
  onlySource: boolean,
  includeHistory = false,
): { skips: number; events: number } {
  const base = onlySource
    ? { skips: t.contextSkips, events: t.contextEvents }
    : { skips: t.skips, events: t.skipEvents };
  if (!includeHistory) return base;
  return {
    skips: base.skips + t.historySkips,
    events: base.events + t.historyEvents,
  };
}

/** Label of the likedElsewhere chip. */
export function likedElsewhereLabel(t: CleanupTrack): string {
  return t.otherPlays > 0
    ? i18n.t("cleanup:reasons.likedElsewhereCount", { n: t.otherPlays })
    : i18n.t("cleanup:reasons.likedElsewhere");
}

export function likedElsewhereHint(): string {
  return i18n.t("cleanup:likedElsewhereHint");
}

/** Active filter kinds (duplicates only when the source can have them). */
export function activeKinds(
  f: CleanupFilters,
  allowDuplicates: boolean,
): ReasonKind[] {
  const kinds: ReasonKind[] = [];
  if (f.notPlayed) kinds.push("notPlayed");
  if (f.neverSinceAdded) kinds.push("neverSinceAdded");
  if (f.skipped) kinds.push("skipped");
  if (f.likedElsewhere) kinds.push("likedElsewhere");
  if (f.unavailable) kinds.push("unavailable");
  if (f.duplicates && allowDuplicates) kinds.push("duplicate");
  return kinds;
}

/** Name of a country code in the UI language ("PH" → "Philippinen"); the code itself when unknown. */
export function countryName(code: string | null | undefined): string | null {
  if (!code) return null;
  try {
    return (
      new Intl.DisplayNames([currentLanguage()], { type: "region" }).of(
        code.toUpperCase(),
      ) ?? code
    );
  } catch {
    return code;
  }
}

/** Label of the "not available" reason, with the account's country when known. */
export function unavailableLabel(country: string | null | undefined): string {
  const name = countryName(country);
  return name
    ? i18n.t("cleanup:reasons.unavailableIn", { country: name })
    : i18n.t("cleanup:reasons.unavailable");
}

/** Reasons of one row for the active filters. country = country of the Spotify account. */
export function trackReasons(
  t: CleanupTrack,
  f: CleanupFilters,
  now: Date,
  allowDuplicates: boolean,
  country: string | null = null,
): Reason[] {
  const reasons: Reason[] = [];
  const nowMs = now.getTime();
  for (const kind of activeKinds(f, allowDuplicates)) {
    if (kind === "notPlayed") {
      const last = time(t.lastPlayedAt);
      if (last === null)
        reasons.push({ kind, label: i18n.t("cleanup:reasons.neverPlayed") });
      else if (nowMs - last >= f.notPlayedDays * DAY_MS) {
        reasons.push({
          kind,
          label: capitalize(
            i18n.t("cleanup:reasons.notPlayedFor", {
              ago: agoLabel(Math.floor((nowMs - last) / DAY_MS)),
            }),
          ),
        });
      }
    } else if (kind === "neverSinceAdded") {
      if (t.playsSinceAdded === 0)
        reasons.push({
          kind,
          label: i18n.t("cleanup:reasons.neverSinceAdded"),
        });
    } else if (kind === "skipped") {
      const { skips, events } = skipNumbers(
        t,
        f.skipOnlySource,
        f.skipIncludeHistory,
      );
      if (
        events > 0 &&
        events >= f.skipMinPlays &&
        (skips / events) * 100 >= f.skipRate
      ) {
        reasons.push({
          kind,
          label: i18n.t("cleanup:reasons.skipped", {
            ratio: formatRatio(skips / events, 0),
            skips,
            events,
          }),
        });
      }
    } else if (kind === "likedElsewhere") {
      if (t.likedElsewhere)
        reasons.push({ kind, label: likedElsewhereLabel(t) });
    } else if (kind === "unavailable") {
      if (t.playable === false)
        reasons.push({ kind, label: unavailableLabel(country) });
    } else if (kind === "duplicate") {
      if (t.duplicateOf !== null)
        reasons.push({
          kind,
          label: i18n.t("cleanup:reasons.duplicate", { n: t.duplicateOf + 1 }),
        });
    }
  }
  return reasons;
}

/** Added within the last protectDays days (protection on). */
export function isProtected(
  t: CleanupTrack,
  f: CleanupFilters,
  now: Date,
): boolean {
  if (!f.protectNew) return false;
  const added = time(t.addedAt);
  return added !== null && now.getTime() - added < f.protectDays * DAY_MS;
}

export function evaluateTracks(
  tracks: CleanupTrack[],
  f: CleanupFilters,
  now: Date,
  allowDuplicates: boolean,
  country: string | null = null,
): EvaluatedTrack[] {
  const active = activeKinds(f, allowDuplicates).length;
  return tracks.map((item) => {
    const reasons = trackReasons(item, f, now, allowDuplicates, country);
    const prot = isProtected(item, f, now);
    const hit =
      active > 0 &&
      (f.mode === "any" ? reasons.length > 0 : reasons.length === active);
    const elsewhereNote =
      item.likedElsewhere && !reasons.some((r) => r.kind === "likedElsewhere");
    return {
      item,
      reasons,
      protected: prot,
      match: hit && !prot,
      elsewhereNote,
    };
  });
}

export type SortKey = "position" | "lastPlayed" | "plays" | "added";
export type SortDir = "asc" | "desc";

/** Natural direction when a column is picked first. */
export const DEFAULT_DIR: Record<SortKey, SortDir> = {
  position: "asc",
  lastPlayed: "asc",
  plays: "asc",
  added: "asc",
};

function sortValue(t: CleanupTrack, key: SortKey): number {
  switch (key) {
    case "position":
      return t.position;
    case "plays":
      return t.plays;
    case "lastPlayed":
      return time(t.lastPlayedAt) ?? Number.NEGATIVE_INFINITY;
    case "added":
      return time(t.addedAt) ?? Number.NEGATIVE_INFINITY;
  }
}

/** Sorted copy; ties keep the playlist order. Missing dates count as oldest. */
export function sortTracks<T extends { item: CleanupTrack }>(
  rows: T[],
  key: SortKey,
  dir: SortDir,
): T[] {
  const sign = dir === "asc" ? 1 : -1;
  return [...rows].sort((a, b) => {
    const va = sortValue(a.item, key);
    const vb = sortValue(b.item, key);
    if (va !== vb) return va < vb ? -sign : sign;
    return a.item.position - b.item.position;
  });
}

/** Estimated download size in bytes at 320 kbit/s. */
export function estimateBytes(durationMs: number): number {
  return Math.max(0, durationMs / 1000) * BYTES_PER_SECOND;
}

/** Decimal units, German: "8,4 GB", "512 MB", "40 kB". */
export function formatBytes(bytes: number): string {
  const nf = (digits: number) =>
    new Intl.NumberFormat(numberLocale(), { maximumFractionDigits: digits });
  if (bytes >= 1e9) return `${nf(1).format(bytes / 1e9)} GB`;
  if (bytes >= 1e6) return `${nf(0).format(bytes / 1e6)} MB`;
  return `${nf(0).format(bytes / 1e3)} kB`;
}

export interface CleanupSummary {
  total: number;
  matches: number;
  durationBefore: number;
  durationAfter: number;
  bytesBefore: number;
  bytesAfter: number;
}

/**
 * Before/after numbers if all matching songs are moved. A song leaves the
 * source with all its occurrences (apply removes every occurrence).
 */
export function summarize(rows: EvaluatedTrack[]): CleanupSummary {
  const removeIds = new Set(
    rows.filter((r) => r.match).map((r) => r.item.track.id),
  );
  let before = 0;
  let after = 0;
  for (const r of rows) {
    before += r.item.track.duration_ms;
    if (!removeIds.has(r.item.track.id)) after += r.item.track.duration_ms;
  }
  return {
    total: rows.length,
    matches: rows.filter((r) => r.match).length,
    durationBefore: before,
    durationAfter: after,
    bytesBefore: estimateBytes(before),
    bytesAfter: estimateBytes(after),
  };
}

/** Selected/matched songs that are liked elsewhere (shown as a warning before moving). */
export function countLikedElsewhere(rows: { item: CleanupTrack }[]): number {
  return rows.filter((r) => r.item.likedElsewhere).length;
}

/** Unique track ids of the songs that occur more than once. */
export function duplicateIds(tracks: CleanupTrack[]): string[] {
  const out: string[] = [];
  for (const t of tracks) {
    if (t.duplicateOf !== null && !out.includes(t.track.id))
      out.push(t.track.id);
  }
  return out;
}

export type SkipDataState = "none" | "recent" | "ok";

/** Skip data exists only since skipTrackerSince; "recent" = less than 90 days. */
export function skipDataState(since: string | null, now: Date): SkipDataState {
  const t = time(since);
  if (t === null) return "none";
  return now.getTime() - t < 90 * DAY_MS ? "recent" : "ok";
}

// ---------- last archive choice per source (localStorage) ----------

const ARCHIVE_KEY = "ys-cleanup-archive";

export type StoredArchive =
  { playlistId: string; name?: string } | { createName: string };

function readAll(): Record<string, StoredArchive> {
  try {
    const raw = localStorage.getItem(ARCHIVE_KEY);
    const data: unknown = raw ? JSON.parse(raw) : {};
    return data && typeof data === "object"
      ? (data as Record<string, StoredArchive>)
      : {};
  } catch {
    return {};
  }
}

export function loadArchiveChoice(sourceId: string): StoredArchive | null {
  const v = readAll()[sourceId];
  if (!v || typeof v !== "object") return null;
  if ("playlistId" in v && typeof v.playlistId === "string") return v;
  if ("createName" in v && typeof v.createName === "string") return v;
  return null;
}

export function saveArchiveChoice(sourceId: string, choice: StoredArchive) {
  try {
    localStorage.setItem(
      ARCHIVE_KEY,
      JSON.stringify({ ...readAll(), [sourceId]: choice }),
    );
  } catch {
    // storage blocked: not remembered
  }
}

/** Request body value for a stored choice. */
export function archiveBody(
  choice: StoredArchive,
): Exclude<CleanupArchive, null> {
  return "playlistId" in choice
    ? { playlistId: choice.playlistId }
    : { createName: choice.createName };
}

export function suggestedArchiveName(sourceName: string): string {
  return i18n.t("cleanup:suggestedArchiveName", { name: sourceName });
}

function capitalize(s: string): string {
  return s.charAt(0).toUpperCase() + s.slice(1);
}
