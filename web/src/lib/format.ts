// Number and duration formatting (German UI).
import type { SpotifyImage } from "@/api/types";

const nf = new Intl.NumberFormat("de-DE");
const nfCompact = new Intl.NumberFormat("de-DE", {
  notation: "compact",
  maximumFractionDigits: 1,
});

export function formatNumber(n: number): string {
  return nf.format(n);
}

export function formatCompact(n: number): string {
  return Math.abs(n) >= 10000 ? nfCompact.format(n) : nf.format(n);
}

/** 0.4567 → "45,7 %" */
export function formatRatio(ratio: number, digits = 1): string {
  return new Intl.NumberFormat("de-DE", {
    style: "percent",
    minimumFractionDigits: 0,
    maximumFractionDigits: digits,
  }).format(ratio);
}

/** 45.67 → "45,67 %" */
export function formatPercent(value: number, digits = 2): string {
  return `${new Intl.NumberFormat("de-DE", { maximumFractionDigits: digits }).format(value)} %`;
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
  if (ms <= 0) return "0 Min.";
  const totalSec = Math.floor(ms / 1000);
  const days = Math.floor(totalSec / 86400);
  const hours = Math.floor((totalSec % 86400) / 3600);
  const minutes = Math.floor((totalSec % 3600) / 60);
  const seconds = totalSec % 60;
  const parts: string[] = [];
  if (days > 0) parts.push(`${formatNumber(days)} T`);
  if (hours > 0) parts.push(`${hours} Std.`);
  if (minutes > 0 && days === 0) parts.push(`${minutes} Min.`);
  if (days === 0 && hours === 0 && seconds > 0) parts.push(`${seconds} Sek.`);
  return parts.length > 0 ? parts.join(" ") : "0 Min.";
}

/** Elapsed time between two dates: "2 Std. 13 Min." (your_spotify intervalToHoursAndMinutes). */
export function formatSpan(start: Date, end: Date): string {
  const minute = 60 * 1000;
  const diff = Math.max(0, end.getTime() - start.getTime());
  const hours = Math.floor(diff / (60 * minute));
  const minutes = Math.floor((diff - hours * 60 * minute) / minute);
  if (hours === 0) return `${minutes} Min.`;
  return `${hours} Std. ${minutes} Min.`;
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
 * Version label of the sidebar: a git commit hash (CI build) is shortened to
 * 7 characters ("Build a7037fb"), a version number gets a "v" ("v1.2.0").
 */
export function formatVersion(version: string): string {
  if (/^[0-9a-f]{40}$/.test(version)) return `Build ${version.slice(0, 7)}`;
  if (version === "dev") return "dev";
  return `v${version}`;
}
