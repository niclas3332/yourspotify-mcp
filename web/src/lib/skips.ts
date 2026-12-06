// Formatting for the skips page (/api/skips).
import type { SkipsResponse } from "@/api/types";
import i18n from "@/i18n";
import { DateFormatter } from "./date";
import { formatRatio, formatTrackLength } from "./format";

/** 0.4321 → "43 %" (rates are 0–1). */
export function formatRate(rate: number): string {
  if (!Number.isFinite(rate) || rate <= 0) return "0 %";
  return formatRatio(Math.min(1, rate), rate < 0.1 ? 1 : 0);
}

/** "Ø 1:12 von 3:30 (34 %)" */
export function formatListened(
  avgListenedMs: number,
  durationMs: number,
  ratio: number,
): string {
  return i18n.t("skips:listened", {
    listened: formatTrackLength(avgListenedMs),
    duration: formatTrackLength(durationMs),
    rate: formatRate(ratio),
  });
}

export type SkipState = "disabled" | "waiting" | "empty" | "data";

/**
 * State of the measured section:
 * - disabled: skip tracker switched off in the settings
 * - waiting: tracker never recorded anything (trackedSince null)
 * - empty: tracker runs, but no playback events in this interval
 * - data: events present
 */
export function measuredState(
  data: Pick<SkipsResponse, "trackedSince" | "totals">,
  trackingEnabled: boolean,
): SkipState {
  if (!data.trackedSince) return trackingEnabled ? "waiting" : "disabled";
  if (data.totals.events === 0) return trackingEnabled ? "empty" : "disabled";
  return "data";
}

/** "seit 3. Dezember 2026" */
export function trackedSinceLabel(trackedSince: string | null): string | null {
  if (!trackedSince) return null;
  const d = new Date(trackedSince);
  if (Number.isNaN(d.getTime())) return null;
  return i18n.t("skips:trackedSince", { date: DateFormatter.longDate(d) });
}

/** True if the measurement started after the start of the interval (partial coverage). */
export function coversIntervalPartially(
  trackedSince: string | null,
  intervalStart: Date,
): boolean {
  if (!trackedSince) return false;
  const d = new Date(trackedSince);
  return !Number.isNaN(d.getTime()) && d.getTime() > intervalStart.getTime();
}

/** Overall skip share: skips / events (0 when no events). */
export function overallRate(totals: SkipsResponse["totals"]): number {
  return totals.events > 0 ? totals.skips / totals.events : 0;
}

/** Bucket for the rate bar color: low < 25 %, mid < 50 %, high ≥ 50 %. */
export function rateLevel(rate: number): "low" | "mid" | "high" {
  if (rate >= 0.5) return "high";
  if (rate >= 0.25) return "mid";
  return "low";
}
