// Formatting for the Wrapped pages.
import i18n from "@/i18n";
import { DateFormatter } from "@/lib/date";
import { formatNumber, numberLocale } from "@/lib/format";

/** "2026-12-04" → local date (no UTC shift). */
export function parseDay(day: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day);
  if (!m) return null;
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
}

/** Covered period: "01.01.2026 – 04.12.2026", one side only, or "". */
export function formatWrappedPeriod(
  from: string | null,
  to: string | null,
): string {
  const f = from ? parseDay(from) : null;
  const t = to ? parseDay(to) : null;
  if (f && t) {
    return `${DateFormatter.dayMonthYear(f)} – ${DateFormatter.dayMonthYear(t)}`;
  }
  if (f)
    return i18n.t("wrapped:period.from", {
      date: DateFormatter.dayMonthYear(f),
    });
  if (t)
    return i18n.t("wrapped:period.to", { date: DateFormatter.dayMonthYear(t) });
  return "";
}

/** 1536 → "2 KB", 1_300_000 → "1,2 MB" */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${formatNumber(bytes)} B`;
  if (bytes < 1024 * 1024)
    return `${formatNumber(Math.round(bytes / 1024))} KB`;
  return `${new Intl.NumberFormat(numberLocale(), { maximumFractionDigits: 1 }).format(bytes / (1024 * 1024))} MB`;
}

/** Sandbox flags of the iframe (same as the server's CSP). */
export const WRAPPED_SANDBOX =
  "allow-scripts allow-popups allow-popups-to-escape-sandbox allow-downloads allow-modals";

/**
 * Sandbox attribute for a view URL. On its own origin (server setting
 * WRAPPED_URL) the Wrapped may keep that origin, so embedded Spotify players
 * work; on the origin of the app it never gets allow-same-origin.
 */
export function wrappedSandbox(
  viewUrl: string,
  appOrigin = window.location.origin,
): string {
  let origin: string;
  try {
    origin = new URL(viewUrl, appOrigin).origin;
  } catch {
    return WRAPPED_SANDBOX;
  }
  return origin === appOrigin
    ? WRAPPED_SANDBOX
    : `${WRAPPED_SANDBOX} allow-same-origin`;
}

/**
 * Features the Wrapped may use inside the iframe. "*" passes them on to
 * iframes inside the Wrapped (e.g. the Spotify player, another origin).
 */
export const WRAPPED_ALLOW =
  "autoplay *; encrypted-media *; fullscreen *; clipboard-write *; picture-in-picture *";
