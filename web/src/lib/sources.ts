// Listening sources ("Woher hörst du?"): labels, colours, links and small
// calculations for /api/sources, /api/track/{id}/sources and the skips page.
// A skip always belongs to its source: the texts never call a song "disliked".
import type {
  HistorySkipStats,
  SourceRef,
  SourceSplit,
  SourcesResponse,
} from "@/api/types";
import i18n from "@/i18n";
import { addDay, dayToUtc, utcToDay } from "./calendar";
import { formatNumber, formatRatio } from "./format";

const DAY_MS = 24 * 60 * 60 * 1000;

/** Fixed order = fixed colour slot per type (colour follows the type, never the rank). */
export const SOURCE_TYPES = [
  "collection",
  "playlist",
  "album",
  "artist",
  "show",
  "none",
] as const;

/** Label of a source type in the UI language. */
export function typeLabel(type: string): string {
  return (SOURCE_TYPES as readonly string[]).includes(type)
    ? i18n.t(`sources:types.${type}`)
    : i18n.t("sources:types.other");
}

/** Index into the --series-N palette (0-based); -1 = "Andere" colour. */
export function typeSlot(type: string): number {
  return (SOURCE_TYPES as readonly string[]).indexOf(type);
}

/**
 * Display name of one source, with fallbacks for missing names. Liked songs
 * always get the name in the UI language (the server sends a German name).
 */
export function sourceName(ref: Pick<SourceRef, "type" | "name">): string {
  if (ref.type === "collection") return i18n.t("sources:names.collection");
  if (ref.name) return ref.name;
  switch (ref.type) {
    case "collection":
      return i18n.t("sources:names.collection");
    case "playlist":
      return i18n.t("sources:names.playlist");
    case "none":
      return i18n.t("sources:names.none");
    case "album":
      return i18n.t("sources:names.album");
    case "artist":
      return i18n.t("sources:names.artist");
    case "show":
      return i18n.t("sources:names.show");
    default:
      return i18n.t("sources:names.unknown");
  }
}

/** Link of a source: playlists on open.spotify.com, albums/artists on their stats page. */
export function sourceLink(
  ref: Pick<SourceRef, "type" | "id">,
): { href: string; external: boolean } | null {
  if (!ref.id) return null;
  if (ref.type === "playlist")
    return {
      href: `https://open.spotify.com/playlist/${encodeURIComponent(ref.id)}`,
      external: true,
    };
  if (ref.type === "album")
    return { href: `/album/${encodeURIComponent(ref.id)}`, external: false };
  if (ref.type === "artist")
    return { href: `/artist/${encodeURIComponent(ref.id)}`, external: false };
  return null;
}

/** Link of the detail page of a source (/sources/detail). */
export function sourceDetailHref(uri: string, split?: SourceSplit): string {
  const q = new URLSearchParams({ uri });
  if (split) q.set("split", split);
  return `/sources/detail?${q}`;
}

/** Default time axis for an interval: day ≤ 31 days, week ≤ 180, month ≤ 800, else year. */
export function defaultSplit(start: Date, end: Date): SourceSplit {
  const days = (end.getTime() - start.getTime()) / DAY_MS;
  if (days <= 31) return "day";
  if (days <= 180) return "week";
  if (days <= 800) return "month";
  return "year";
}

/** Share (0–1) of one type among the plays with a known source. */
export function typeShare(
  data: Pick<SourcesResponse, "byType" | "totals">,
  type: string,
): number {
  if (data.totals.known <= 0) return 0;
  const c = data.byType.find((b) => b.type === type)?.count ?? 0;
  return c / data.totals.known;
}

/** Types present in the data, in the fixed order (unknown types at the end). */
export function presentTypes(
  data: Pick<SourcesResponse, "byType" | "timeline">,
): string[] {
  const set = new Set<string>(
    data.byType.filter((b) => b.count > 0).map((b) => b.type),
  );
  for (const t of data.timeline)
    for (const [k, v] of Object.entries(t.counts)) if (v > 0) set.add(k);
  return [...set].sort((a, b) => {
    const sa = typeSlot(a);
    const sb = typeSlot(b);
    return (sa < 0 ? 99 : sa) - (sb < 0 ? 99 : sb) || a.localeCompare(b);
  });
}

/** Start of the period after `day` (YYYY-MM-DD) for the split. */
export function nextPeriod(day: string, split: SourceSplit): string {
  if (split === "day") return addDay(day, 1);
  if (split === "week") return addDay(day, 7);
  const d = new Date(dayToUtc(day));
  if (split === "month")
    return utcToDay(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 1));
  return utcToDay(Date.UTC(d.getUTCFullYear() + 1, 0, 1));
}

/**
 * Adds empty periods between the first and the last entry, so the time axis
 * has no hidden gaps. Stops after 5000 steps (bad input).
 */
export function fillTimeline(
  timeline: SourcesResponse["timeline"],
  split: SourceSplit,
): SourcesResponse["timeline"] {
  const sorted = [...timeline].sort((a, b) => a.date.localeCompare(b.date));
  const first = sorted[0];
  const last = sorted[sorted.length - 1];
  if (!first || !last || Number.isNaN(dayToUtc(first.date))) return sorted;
  const byDate = new Map(sorted.map((t) => [t.date, t]));
  const out: SourcesResponse["timeline"] = [];
  let day = first.date;
  for (let guard = 0; day <= last.date && guard < 5000; guard++) {
    out.push(byDate.get(day) ?? { date: day, counts: {} });
    byDate.delete(day);
    day = nextPeriod(day, split);
  }
  // Entries that do not lie on the step grid (e.g. other week start) are kept.
  if (byDate.size > 0)
    return [...out, ...byDate.values()].sort((a, b) =>
      a.date.localeCompare(b.date),
    );
  return out;
}

/** Timeline rows with a value (0 if missing) for every type. */
export function timelineRows(
  timeline: SourcesResponse["timeline"],
  types: string[],
): ({ date: string; total: number } & Record<string, number | string>)[] {
  return timeline.map((t) => {
    const row: { date: string; total: number } & Record<
      string,
      number | string
    > = { date: t.date, total: 0 };
    for (const type of types) {
      const v = t.counts[type] ?? 0;
      row[type] = v;
      row.total += v;
    }
    return row;
  });
}

/** "43 % übersprungen (3 von 7)" or null without measured playbacks. */
export function skipRateText(skips: number, events: number): string | null {
  if (events <= 0) return null;
  return i18n.t("sources:skipRate", {
    rate: formatRatio(skips / events, 0),
    skips: formatNumber(skips),
    events: formatNumber(events),
  });
}

/** Compact skips per source: "Lieblingssongs 4/5 · Mood 0/3" (only sources with playbacks). */
export function formatSourceSkips(
  sources: (Pick<SourceRef, "type" | "name"> & {
    events: number;
    skips: number;
  })[],
): string {
  return sources
    .filter((s) => s.events > 0)
    .map((s) => `${sourceName(s)} ${s.skips}/${s.events}`)
    .join(" · ");
}

/** "12, davon 3 übersprungen" */
export function countWithSkips(count: number, skips: number): string {
  return i18n.t("sources:countWithSkips", {
    n: formatNumber(count),
    skips: formatNumber(skips),
  });
}

/** Data-export lines of the song page; parts without data are left out. */
export function historyLines(
  h: HistorySkipStats | null | undefined,
): { label: string; value: string }[] {
  if (!h || h.entries <= 0) return [];
  const lines = [
    {
      label: i18n.t("sources:history.entries"),
      value: countWithSkips(h.entries, h.skips),
    },
  ];
  if (h.chosen > 0)
    lines.push({
      label: i18n.t("sources:history.chosen"),
      value: countWithSkips(h.chosen, h.chosenSkips),
    });
  if (h.passive > 0)
    lines.push({
      label: i18n.t("sources:history.passive"),
      value: countWithSkips(h.passive, h.passiveSkips),
    });
  return lines;
}
