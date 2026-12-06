// Number and duration formatting (in the UI language).
import type { SpotifyImage } from "@/api/types";
import i18n, { currentLanguage } from "@/i18n";

/** Locale for numbers: German UI → de-DE, English UI → en-US. */
export function numberLocale(): string {
  return currentLanguage() === "de" ? "de-DE" : "en-US";
}

const formatters = new Map<string, Intl.NumberFormat>();

/** Cached Intl.NumberFormat for the current UI language. */
function nf(options: Intl.NumberFormatOptions = {}): Intl.NumberFormat {
  const locale = numberLocale();
  const key = `${locale}|${JSON.stringify(options)}`;
  let f = formatters.get(key);
  if (!f) {
    f = new Intl.NumberFormat(locale, options);
    formatters.set(key, f);
  }
  return f;
}

export function formatNumber(n: number): string {
  return nf().format(n);
}

export function formatCompact(n: number): string {
  return Math.abs(n) >= 10000
    ? nf({ notation: "compact", maximumFractionDigits: 1 }).format(n)
    : nf().format(n);
}

/** 0.4567 → "45,7 %" */
export function formatRatio(ratio: number, digits = 1): string {
  return nf({
    style: "percent",
    minimumFractionDigits: 0,
    maximumFractionDigits: digits,
  }).format(ratio);
}

/** 45.67 → "45,67 %" */
export function formatPercent(value: number, digits = 2): string {
  return i18n.t("common:format.percent", {
    value: nf({ maximumFractionDigits: digits }).format(value),
  });
}

/** Song length: 225000 → "3:45" */
export function formatTrackLength(ms: number): string {
  const total = Math.max(0, Math.round(ms / 1000));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const ss = String(s).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${ss}` : `${m}:${ss}`;
}

/** Listening time: "3 T 4 Std. 12 Min." (largest two or three units, no seconds above one hour). */
export function formatDuration(ms: number): string {
  const unit = (key: "days" | "hours" | "minutes" | "seconds", n: string) =>
    i18n.t(`common:duration.${key}`, { n });
  if (ms <= 0) return unit("minutes", "0");
  const totalSec = Math.floor(ms / 1000);
  const days = Math.floor(totalSec / 86400);
  const hours = Math.floor((totalSec % 86400) / 3600);
  const minutes = Math.floor((totalSec % 3600) / 60);
  const seconds = totalSec % 60;
  const parts: string[] = [];
  if (days > 0) parts.push(unit("days", formatNumber(days)));
  if (hours > 0) parts.push(unit("hours", String(hours)));
  if (minutes > 0 && days === 0) parts.push(unit("minutes", String(minutes)));
  if (days === 0 && hours === 0 && seconds > 0)
    parts.push(unit("seconds", String(seconds)));
  return parts.length > 0 ? parts.join(" ") : unit("minutes", "0");
}

/** Elapsed time between two dates: "2 Std. 13 Min." (your_spotify intervalToHoursAndMinutes). */
export function formatSpan(start: Date, end: Date): string {
  const minute = 60 * 1000;
  const diff = Math.max(0, end.getTime() - start.getTime());
  const hours = Math.floor(diff / (60 * minute));
  const minutes = Math.floor((diff - hours * 60 * minute) / minute);
  const m = i18n.t("common:duration.minutes", { n: String(minutes) });
  if (hours === 0) return m;
  return `${i18n.t("common:duration.hours", { n: String(hours) })} ${m}`;
}

/** Minutes, formatted: 125000 ms → "2" */
export function formatMinutes(ms: number): string {
  return formatNumber(Math.floor(ms / 60000));
}

/**
 * Picks the smallest image that is at least `size` CSS px (× device pixel
 * ratio). Images without dimensions: the first one (Spotify lists them
 * largest first).
 */
export function pickImage(
  images: SpotifyImage[] | null | undefined,
  size: number,
): string | undefined {
  if (!images || images.length === 0) return undefined;
  const ratio =
    typeof window !== "undefined" ? (window.devicePixelRatio ?? 1) : 1;
  const real = size * ratio;
  const sized = images.filter((i) => i.width && i.height);
  if (sized.length === 0) return images[0]?.url;
  const sorted = [...sized].sort(
    (a, b) => a.width! + a.height! - (b.width! + b.height!),
  );
  return (
    sorted.find((i) => i.width! >= real && i.height! >= real) ?? sorted.at(-1)
  )?.url;
}

/** "Artist A, Artist B" */
export function joinNames(items: { name: string }[] | undefined): string {
  return (items ?? []).map((i) => i.name).join(", ");
}

/** Single cover URL (backup/cleanup TrackRef, PlaylistRef) as image list for <Cover>. */
export function imageFromUrl(
  url: string | null | undefined,
): SpotifyImage[] | null {
  return url ? [{ url, width: null, height: null }] : null;
}

/**
 * Version label of the sidebar: a version number gets a "v" ("v1.2.0"); a
 * build after a release (git describe "1.2.0-2-gabc1234") shows the release
 * plus the number of commits since then ("v1.2.0+2"); a bare commit hash
 * (older builds) is shortened to 7 characters ("Build a7037fb").
 */
export function formatVersion(version: string): string {
  const describe = /^(\d+\.\d+\.\d+)-(\d+)-g[0-9a-f]+$/.exec(version);
  if (describe) return `v${describe[1]}+${describe[2]}`;
  if (/^[0-9a-f]{40}$/.test(version)) return `Build ${version.slice(0, 7)}`;
  if (version === "dev") return "dev";
  return `v${version}`;
}
