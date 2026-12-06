// Date helpers. Formatting uses the user's settings.dateFormat
// ("default" = browser locale, else a locale code), like your_spotify's
// DateFormatter (apps/client/src/services/date.ts).
import type { Timesplit } from "@/api/types";
import i18n from "@/i18n";

const DAY_MS = 24 * 60 * 60 * 1000;

/** timeSplit for a range, same thresholds as your_spotify. */
export function getAppropriateTimesplitFromRange(
  start: Date,
  end: Date,
): Timesplit {
  const days = (end.getTime() - start.getTime()) / DAY_MS;
  if (days <= 2) return "hour";
  if (days <= 60) return "day";
  if (days <= 800) return "month";
  return "year";
}

let locale: string | undefined;

/** "default" (or empty) = browser locale. */
export function setDateLocale(format: string | null | undefined) {
  locale = !format || format === "default" ? undefined : format;
}

export function getDateLocale(): string | undefined {
  return locale;
}

function fmt(options: Intl.DateTimeFormatOptions, date: Date): string {
  try {
    return new Intl.DateTimeFormat(locale, options).format(date);
  } catch {
    // unknown locale code: browser locale
    return new Intl.DateTimeFormat(undefined, options).format(date);
  }
}

export const DateFormatter = {
  hourOfDay(hour: number) {
    const d = new Date();
    d.setHours(hour, 0, 0, 0);
    return fmt({ hour: "2-digit", minute: "2-digit" }, d);
  },
  hour: (date: Date) => fmt({ hour: "2-digit", minute: "2-digit" }, date),
  year: (date: Date) => fmt({ year: "numeric" }, date),
  dayMonth: (date: Date) => fmt({ day: "2-digit", month: "2-digit" }, date),
  weekdayDayMonth: (date: Date) =>
    fmt({ weekday: "short", day: "2-digit", month: "2-digit" }, date),
  monthShort: (date: Date) => fmt({ month: "short" }, date),
  month: (date: Date) => fmt({ month: "long" }, date),
  monthYear: (date: Date) => fmt({ month: "long", year: "numeric" }, date),
  monthYearShort: (date: Date) =>
    fmt({ month: "2-digit", year: "numeric" }, date),
  dayMonthYear: (date: Date) =>
    fmt({ day: "2-digit", month: "2-digit", year: "numeric" }, date),
  longDate: (date: Date) =>
    fmt(
      { weekday: "long", day: "numeric", month: "long", year: "numeric" },
      date,
    ),
  hourDayMonthYear: (date: Date) =>
    fmt(
      {
        hour: "2-digit",
        minute: "2-digit",
        day: "2-digit",
        month: "2-digit",
        year: "numeric",
      },
      date,
    ),
  dateTime: (date: Date) =>
    fmt(
      {
        day: "2-digit",
        month: "2-digit",
        year: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      },
      date,
    ),
  /** Today: time only; older: date and time (your_spotify listenedAt). */
  listenedAt(date: Date, now = new Date()) {
    if (
      now.getTime() - date.getTime() < DAY_MS &&
      now.getDate() === date.getDate()
    ) {
      return fmt({ hour: "2-digit", minute: "2-digit" }, date);
    }
    return fmt(
      {
        day: "2-digit",
        month: "2-digit",
        year: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      },
      date,
    );
  },
};

/** "01.03.2026 – 31.03.2026" (short ranges) or "03.2026 – 05.2026". */
export function intervalToDisplay(start: Date, end: Date): string {
  const days = (end.getTime() - start.getTime()) / DAY_MS;
  if (days < 60)
    return `${DateFormatter.dayMonthYear(start)} – ${DateFormatter.dayMonthYear(end)}`;
  return `${DateFormatter.monthYearShort(start)} – ${DateFormatter.monthYearShort(end)}`;
}

/** Relative time in the UI language ("vor 3 Tagen", "3 days ago"). */
export function relativeTime(date: Date, now = new Date()): string {
  const rtf = new Intl.RelativeTimeFormat(i18n.resolvedLanguage ?? "en", {
    numeric: "auto",
  });
  const diffSec = Math.round((date.getTime() - now.getTime()) / 1000);
  const abs = Math.abs(diffSec);
  if (abs < 60) return rtf.format(diffSec, "second");
  if (abs < 3600) return rtf.format(Math.round(diffSec / 60), "minute");
  if (abs < 86400) return rtf.format(Math.round(diffSec / 3600), "hour");
  if (abs < 86400 * 30) return rtf.format(Math.round(diffSec / 86400), "day");
  if (abs < 86400 * 365)
    return rtf.format(Math.round(diffSec / (86400 * 30)), "month");
  return rtf.format(Math.round(diffSec / (86400 * 365)), "year");
}

export function startOfDay(d: Date): Date {
  const x = new Date(d);
  x.setHours(0, 0, 0, 0);
  return x;
}

export function endOfDay(d: Date): Date {
  const x = new Date(d);
  x.setHours(23, 59, 59, 999);
  return x;
}

/** Week starts on Monday (German convention). */
export function startOfWeek(d: Date): Date {
  const x = startOfDay(d);
  const day = (x.getDay() + 6) % 7; // Monday = 0
  x.setDate(x.getDate() - day);
  return x;
}

export function startOfMonth(d: Date): Date {
  const x = startOfDay(d);
  x.setDate(1);
  return x;
}

export function startOfYear(d: Date): Date {
  const x = startOfMonth(d);
  x.setMonth(0);
  return x;
}

export function addDays(d: Date, n: number): Date {
  const x = new Date(d);
  x.setDate(x.getDate() + n);
  return x;
}

export function addMonths(d: Date, n: number): Date {
  const x = new Date(d);
  x.setMonth(x.getMonth() + n);
  return x;
}

/** yyyy-mm-dd in local time (for <input type="date">). */
export function toInputDate(d: Date): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** Parses yyyy-mm-dd as local date (null if invalid). */
export function fromInputDate(value: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (!m) return null;
  const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  return Number.isNaN(d.getTime()) ? null : d;
}
