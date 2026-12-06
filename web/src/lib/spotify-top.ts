// Spotify's own top lists over time: URL params and rank changes.
import type {
  SpotifyTopEntry,
  SpotifyTopKind,
  SpotifyTopRange,
} from "@/api/types";
import i18n from "@/i18n";

/** Options of the list kind switch (translated at call time). */
export function kindOptions(): { value: SpotifyTopKind; label: string }[] {
  return [
    { value: "tracks", label: i18n.t("spotifyTop:kind.tracks") },
    { value: "artists", label: i18n.t("spotifyTop:kind.artists") },
  ];
}

/** Options of the Spotify range switch (translated at call time). */
export function rangeOptions(): { value: SpotifyTopRange; label: string }[] {
  return [
    { value: "short_term", label: i18n.t("spotifyTop:range.short_term") },
    { value: "medium_term", label: i18n.t("spotifyTop:range.medium_term") },
    { value: "long_term", label: i18n.t("spotifyTop:range.long_term") },
  ];
}

/** URL value → kind (default tracks). */
export function parseKind(v: string | null): SpotifyTopKind {
  return v === "artists" ? "artists" : "tracks";
}

/** URL value → range (default short_term). */
export function parseRange(v: string | null): SpotifyTopRange {
  return v === "medium_term" || v === "long_term" ? v : "short_term";
}

/** URL value → snapshot id (undefined = newest). */
export function parseSnapshot(v: string | null): number | undefined {
  if (!v || !/^\d+$/.test(v)) return undefined;
  return Number(v);
}

export type RankChange =
  | { type: "up"; by: number }
  | { type: "down"; by: number }
  | { type: "new" }
  | { type: "same" }
  /** first snapshot: nothing to compare with */
  | { type: "none" };

/**
 * Change against the previous snapshot. previousRank null means "new", but
 * only when a previous snapshot exists; in the first snapshot every entry has
 * previousRank null and nothing is compared.
 */
export function rankChange(
  e: Pick<SpotifyTopEntry, "rank" | "previousRank">,
  hasPrevious: boolean,
): RankChange {
  if (!hasPrevious) return { type: "none" };
  if (e.previousRank === null) return { type: "new" };
  const d = e.previousRank - e.rank;
  if (d > 0) return { type: "up", by: d };
  if (d < 0) return { type: "down", by: -d };
  return { type: "same" };
}

/** Short text of a change: "▲3", "▼2", "neu", "=" (empty without comparison). */
export function rankChangeText(c: RankChange): string {
  switch (c.type) {
    case "up":
      return `▲${c.by}`;
    case "down":
      return `▼${c.by}`;
    case "new":
      return i18n.t("spotifyTop:change.new");
    case "same":
      return "=";
    case "none":
      return "";
  }
}

/** Screen reader text of a change. */
export function rankChangeLabel(c: RankChange): string {
  switch (c.type) {
    case "up":
      return i18n.t("spotifyTop:changeLabel.up", { count: c.by });
    case "down":
      return i18n.t("spotifyTop:changeLabel.down", { count: c.by });
    case "new":
      return i18n.t("spotifyTop:changeLabel.new");
    case "same":
      return i18n.t("spotifyTop:changeLabel.same");
    case "none":
      return "";
  }
}

/** Counts per change type, for the summary line. */
export function changeSummary(
  entries: Pick<SpotifyTopEntry, "rank" | "previousRank">[],
  hasPrevious: boolean,
) {
  const out = { up: 0, down: 0, new: 0, same: 0 };
  if (!hasPrevious) return out;
  for (const e of entries) {
    const c = rankChange(e, true);
    if (c.type !== "none") out[c.type] += 1;
  }
  return out;
}
