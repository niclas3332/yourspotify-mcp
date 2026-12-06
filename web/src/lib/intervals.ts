// Interval presets and URL (de)serialisation, after your_spotify's
// apps/client/src/services/intervals.ts. URL names stay the original English
// ones ("Today", "This week", …) so share links of both apps are compatible.
import type { Timesplit } from "@/api/types";
import i18n from "@/i18n";
import {
  addDays,
  getAppropriateTimesplitFromRange,
  startOfDay,
  startOfMonth,
  startOfWeek,
  startOfYear,
} from "./date";

export interface Interval {
  start: Date;
  end: Date;
  timesplit: Timesplit;
}

export type PresetName = "today" | "week" | "month" | "year";

export type IntervalDetail =
  | { type: "preset"; name: PresetName }
  | { type: "userbased"; name: "all" }
  | { type: "custom"; start: Date; end: Date };

export interface ResolvedInterval {
  detail: IntervalDetail;
  interval: Interval;
}

interface PresetDef {
  name: PresetName | "all";
  urlName: string;
}

/** Order of the interval selector. Labels: presetLabel(name). */
export const INTERVAL_OPTIONS: readonly PresetDef[] = [
  { name: "today", urlName: "Today" },
  { name: "week", urlName: "This week" },
  { name: "month", urlName: "This month" },
  { name: "year", urlName: "This year" },
  { name: "all", urlName: "All" },
];

/** Label of a preset in the UI language ("Heute", "Today", …). */
export function presetLabel(name: PresetName | "all"): string {
  return i18n.t(`common:intervals.${name}`);
}

export const DEFAULT_DETAIL: IntervalDetail = { type: "preset", name: "today" };

export function detailFromName(name: PresetName | "all"): IntervalDetail {
  return name === "all"
    ? { type: "userbased", name: "all" }
    : { type: "preset", name };
}

export function detailKey(detail: IntervalDetail): string {
  return detail.type === "custom" ? "custom" : detail.name;
}

export function detailLabel(detail: IntervalDetail): string {
  if (detail.type === "custom") return i18n.t("common:intervals.custom");
  return presetLabel(detail.name);
}

/** First listen minus one day (your_spotify getFirstListenedAt). */
export function allTimeStart(
  firstListenedAt: string | null | undefined,
  now: Date,
): Date {
  if (firstListenedAt) {
    const d = new Date(firstListenedAt);
    if (!Number.isNaN(d.getTime())) return addDays(d, -1);
  }
  return startOfYear(now);
}

/**
 * Turns a detail into concrete dates. "now" is fixed at resolve time so that
 * query keys stay stable until the user picks an interval again.
 */
export function resolveInterval(
  detail: IntervalDetail,
  firstListenedAt: string | null | undefined,
  now: Date = new Date(),
): Interval {
  switch (detail.type) {
    case "preset":
      switch (detail.name) {
        case "today":
          return { start: startOfDay(now), end: now, timesplit: "hour" };
        case "week":
          return { start: startOfWeek(now), end: now, timesplit: "day" };
        case "month":
          return { start: startOfMonth(now), end: now, timesplit: "day" };
        case "year":
          return { start: startOfYear(now), end: now, timesplit: "month" };
      }
      break;
    case "userbased": {
      const start = allTimeStart(firstListenedAt, now);
      return {
        start,
        end: now,
        timesplit: getAppropriateTimesplitFromRange(start, now),
      };
    }
    case "custom":
      return {
        start: detail.start,
        end: detail.end,
        timesplit: getAppropriateTimesplitFromRange(detail.start, detail.end),
      };
  }
  return { start: startOfDay(now), end: now, timesplit: "hour" };
}

/** URL params for a detail: {gname} or {gtype, gstart, gend}. */
export function detailToQuery(
  detail: IntervalDetail,
  prefix: string,
): Record<string, string> {
  if (detail.type === "custom") {
    return {
      [`${prefix}type`]: "custom",
      [`${prefix}start`]: detail.start.toISOString(),
      [`${prefix}end`]: detail.end.toISOString(),
    };
  }
  const def = INTERVAL_OPTIONS.find((o) => o.name === detail.name);
  return { [`${prefix}name`]: def?.urlName ?? "Today" };
}

/** Reads a detail from URL params. Unknown or missing → null. */
export function queryToDetail(
  params: URLSearchParams,
  prefix: string,
): IntervalDetail | null {
  const type = params.get(`${prefix}type`);
  const start = params.get(`${prefix}start`);
  const end = params.get(`${prefix}end`);
  const name = params.get(`${prefix}name`);
  if (type === "custom" && start && end) {
    const s = parseDate(start);
    const e = parseDate(end);
    if (s && e && s.getTime() < e.getTime())
      return { type: "custom", start: s, end: e };
    return null;
  }
  if (name) {
    const decoded = safeDecode(name);
    const def = INTERVAL_OPTIONS.find(
      (o) => o.urlName === decoded || o.name === decoded,
    );
    if (def) return detailFromName(def.name);
  }
  return null;
}

/** Removes the interval params (and nothing else) from a URLSearchParams copy. */
export function stripIntervalParams(
  params: URLSearchParams,
  prefix: string,
): URLSearchParams {
  const copy = new URLSearchParams(params);
  for (const k of ["type", "start", "end", "name"])
    copy.delete(`${prefix}${k}`);
  return copy;
}

function parseDate(value: string): Date | null {
  // ISO (this app) or Date.toString() (your_spotify) or Unix milliseconds
  const asNumber = Number(value);
  const d =
    Number.isFinite(asNumber) && /^\d+$/.test(value)
      ? new Date(asNumber)
      : new Date(value);
  return Number.isNaN(d.getTime()) ? null : d;
}

function safeDecode(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

/** Same-length period right before [start, end] (your_spotify getLastPeriod). */
export function getLastPeriod(
  start: Date,
  end: Date,
): { start: Date; end: Date } {
  const diff = end.getTime() - start.getTime();
  return {
    start: new Date(start.getTime() - diff),
    end: new Date(end.getTime() - diff),
  };
}

/** Presets of the custom range dialog (your_spotify RangePicker). */
export function customRangePresets(
  now = new Date(),
): { label: string; start: Date; end: Date }[] {
  const day = 24 * 60 * 60 * 1000;
  const yesterday = addDays(startOfDay(now), -1);
  const lastWeekStart = addDays(startOfWeek(now), -7);
  const lastMonthStart = new Date(now.getFullYear(), now.getMonth() - 1, 1);
  const lastYearStart = new Date(now.getFullYear() - 1, 0, 1);
  const endOf = (d: Date) => new Date(d.getTime() - 1);
  const minusMonths = (n: number) => {
    const d = new Date(now);
    d.setMonth(d.getMonth() - n);
    return d;
  };
  const minusYears = (n: number) => {
    const d = new Date(now);
    d.setFullYear(d.getFullYear() - n);
    return d;
  };
  const label = (key: string) => i18n.t(`common:intervals.presets.${key}`);
  return [
    {
      label: label("yesterday"),
      start: yesterday,
      end: endOf(startOfDay(now)),
    },
    {
      label: label("lastWeek"),
      start: lastWeekStart,
      end: endOf(startOfWeek(now)),
    },
    {
      label: label("lastMonth"),
      start: lastMonthStart,
      end: endOf(startOfMonth(now)),
    },
    {
      label: label("lastYear"),
      start: lastYearStart,
      end: endOf(startOfYear(now)),
    },
    {
      label: label("last24Hours"),
      start: new Date(now.getTime() - day),
      end: now,
    },
    {
      label: label("last7Days"),
      start: new Date(now.getTime() - 7 * day),
      end: now,
    },
    { label: label("last30Days"), start: minusMonths(1), end: now },
    { label: label("last3Months"), start: minusMonths(3), end: now },
    { label: label("last12Months"), start: minusYears(1), end: now },
    { label: label("last2Years"), start: minusYears(2), end: now },
    { label: label("last10Years"), start: minusYears(10), end: now },
  ];
}

/** Stable string for query keys. */
export function intervalKey(interval: Pick<Interval, "start" | "end">): string {
  return `${interval.start.getTime()}-${interval.end.getTime()}`;
}
