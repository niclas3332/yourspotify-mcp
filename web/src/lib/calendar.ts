// Listening calendar (/calendar): heatmap layout, colour levels, streak labels
// and day ranges in the user's time zone. Days are "YYYY-MM-DD" strings in the
// user's time zone (GET /api/calendar), so date math here runs on UTC dates
// and never on the browser's local time.
import type { CalendarDay, Streak } from "@/api/types";
import i18n from "@/i18n";
import { DateFormatter } from "./date";
import { numberLocale } from "./format";

const DAY_MS = 24 * 60 * 60 * 1000;

/** Short month name, 0 = January (UI language). */
export function monthShort(month: number): string {
  return i18n.t(`calendar:months.${month}`);
}

/** Short weekday names, Monday first (UI language). */
export function weekdaysShort(): string[] {
  return Array.from({ length: 7 }, (_, i) => i18n.t(`calendar:weekdays.${i}`));
}

export type Level = 0 | 1 | 2 | 3 | 4;

export interface HeatCell {
  date: string;
  count: number;
  durationMs: number;
  level: Level;
  /** 0 = Monday … 6 = Sunday */
  weekday: number;
  /** column */
  week: number;
}

export interface YearGrid {
  /** columns (weeks, Monday first) of 7 rows; null = day outside the year */
  weeks: (HeatCell | null)[][];
  /** first column of each month */
  months: { week: number; month: number }[];
}

function pad(n: number): string {
  return String(n).padStart(2, "0");
}

/** UTC midnight ms → "YYYY-MM-DD" */
export function utcToDay(ms: number): string {
  const d = new Date(ms);
  return `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;
}

/** "YYYY-MM-DD" → UTC midnight ms (NaN if invalid). */
export function dayToUtc(day: string): number {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day);
  if (!m) return Number.NaN;
  return Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
}

export function addDay(day: string, n: number): string {
  return utcToDay(dayToUtc(day) + n * DAY_MS);
}

/** Local Date of that calendar day (for formatting only). */
export function dayToLocalDate(day: string): Date {
  const d = new Date(dayToUtc(day));
  return new Date(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate());
}

/**
 * Thresholds for levels 1–3 (quartiles of the non-zero counts). A count above
 * the third threshold is level 4; the maximum is always level 4.
 */
export function levelThresholds(counts: number[]): [number, number, number] {
  const sorted = counts.filter((c) => c > 0).sort((a, b) => a - b);
  if (sorted.length === 0) return [0, 0, 0];
  const q = (p: number) =>
    sorted[Math.min(sorted.length - 1, Math.floor(p * (sorted.length - 1)))]!;
  return [q(0.25), q(0.5), q(0.75)];
}

export function levelOf(
  count: number,
  thresholds: [number, number, number],
  max: number,
): Level {
  if (count <= 0) return 0;
  if (count >= max) return 4;
  if (count <= thresholds[0]) return 1;
  if (count <= thresholds[1]) return 2;
  if (count <= thresholds[2]) return 3;
  return 4;
}

/** GitHub-style grid: one column per week (Monday first), rows Monday … Sunday. */
export function buildYearGrid(year: number, days: CalendarDay[]): YearGrid {
  const byDate = new Map(days.map((d) => [d.date, d]));
  const counts = days.map((d) => d.count);
  const thresholds = levelThresholds(counts);
  const max = counts.length > 0 ? Math.max(...counts) : 0;

  const jan1 = Date.UTC(year, 0, 1);
  const dec31 = Date.UTC(year, 11, 31);
  const lead = (new Date(jan1).getUTCDay() + 6) % 7; // days before Jan 1 in the first column
  const gridStart = jan1 - lead * DAY_MS;
  const totalDays = Math.round((dec31 - gridStart) / DAY_MS) + 1;
  const columns = Math.ceil(totalDays / 7);

  const weeks: (HeatCell | null)[][] = [];
  for (let w = 0; w < columns; w++) {
    const col: (HeatCell | null)[] = [];
    for (let wd = 0; wd < 7; wd++) {
      const ms = gridStart + (w * 7 + wd) * DAY_MS;
      if (ms < jan1 || ms > dec31) {
        col.push(null);
        continue;
      }
      const date = utcToDay(ms);
      const d = byDate.get(date);
      const count = d?.count ?? 0;
      col.push({
        date,
        count,
        durationMs: d?.durationMs ?? 0,
        level: levelOf(count, thresholds, max),
        weekday: wd,
        week: w,
      });
    }
    weeks.push(col);
  }

  const months: { week: number; month: number }[] = [];
  for (let m = 0; m < 12; m++) {
    const first = Date.UTC(year, m, 1);
    months.push({
      week: Math.floor((first - gridStart) / DAY_MS / 7),
      month: m,
    });
  }
  return { weeks, months };
}

/** Ms by which the time zone is ahead of UTC at that instant. */
function zoneOffset(instant: number, timeZone: string): number {
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone,
    hourCycle: "h23",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).formatToParts(new Date(instant));
  const get = (type: string) =>
    Number(parts.find((p) => p.type === type)?.value);
  const asUtc = Date.UTC(
    get("year"),
    get("month") - 1,
    get("day"),
    get("hour"),
    get("minute"),
    get("second"),
  );
  return asUtc - Math.floor(instant / 1000) * 1000;
}

/** Instant of 00:00 of that day in the time zone (browser time zone if unknown). */
export function zonedMidnight(
  day: string,
  timeZone: string | null | undefined,
): Date {
  const utc = dayToUtc(day);
  if (timeZone) {
    try {
      let t = utc - zoneOffset(utc, timeZone);
      t = utc - zoneOffset(t, timeZone); // second pass for DST changes
      return new Date(t);
    } catch {
      // unknown time zone: fall through
    }
  }
  return dayToLocalDate(day);
}

/** Start and end (inclusive, last ms) of a user-time-zone day, for gethistory. */
export function zonedDayRange(
  day: string,
  timeZone: string | null | undefined,
): { start: Date; end: Date } {
  const start = zonedMidnight(day, timeZone);
  const next = zonedMidnight(addDay(day, 1), timeZone);
  return { start, end: new Date(next.getTime() - 1) };
}

/** Today as "YYYY-MM-DD" in the time zone. */
export function todayIn(
  timeZone: string | null | undefined,
  now = new Date(),
): string {
  try {
    const parts = new Intl.DateTimeFormat("en-CA", {
      timeZone: timeZone || undefined,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).formatToParts(now);
    const get = (type: string) =>
      parts.find((p) => p.type === type)?.value ?? "";
    return `${get("year")}-${get("month")}-${get("day")}`;
  } catch {
    return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
  }
}

/** Days of the year that have passed up to today (all days for past years). */
export function daysSoFar(year: number, today: string): number {
  const ty = Number(today.slice(0, 4));
  if (year > ty) return 0;
  const end = year < ty ? Date.UTC(year, 11, 31) : dayToUtc(today);
  return Math.round((end - Date.UTC(year, 0, 1)) / DAY_MS) + 1;
}

export function dayCountLabel(n: number): string {
  return i18n.t("calendar:days", {
    count: n,
    n: new Intl.NumberFormat(numberLocale()).format(n),
  });
}

/** "03.03. – 14.03.2026", "28.12.2025 – 04.01.2026" or one day. */
export function formatDayRange(start: string, end: string): string {
  const s = dayToLocalDate(start);
  const e = dayToLocalDate(end);
  if (start === end) return DateFormatter.dayMonthYear(e);
  if (s.getFullYear() === e.getFullYear())
    return `${DateFormatter.dayMonth(s)} – ${DateFormatter.dayMonthYear(e)}`;
  return `${DateFormatter.dayMonthYear(s)} – ${DateFormatter.dayMonthYear(e)}`;
}

/** Tile text of a streak. */
export function streakDisplay(s: Streak | null): {
  value: string;
  detail: string;
} {
  if (!s || s.days <= 0)
    return { value: "–", detail: i18n.t("calendar:streak.none") };
  return {
    value: dayCountLabel(s.days),
    detail: formatDayRange(s.start, s.end),
  };
}

/** Hint for the current streak: still open today? */
export function currentStreakHint(s: Streak | null, today: string): string {
  if (!s || s.days <= 0) return i18n.t("calendar:streak.startHint");
  if (s.end === today)
    return i18n.t("calendar:streak.activeToday", {
      date: DateFormatter.dayMonthYear(dayToLocalDate(s.start)),
    });
  return i18n.t("calendar:streak.notYetToday");
}

/** "1 Min." style minutes for the tooltip. */
export function minutesLabel(ms: number): string {
  const m = Math.round(ms / 60000);
  return i18n.t("calendar:minutes", {
    n: new Intl.NumberFormat(numberLocale()).format(m),
  });
}
