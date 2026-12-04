// Extra formatting for the skips page (lib/skips.ts holds the shared helpers).

/** Number of rows per "Mehr laden" step. */
export const SKIPS_PAGE = 50;

/** Width of a rate meter fill in percent (0–100), rates are 0–1. */
export function meterWidth(rate: number): number {
  if (!Number.isFinite(rate) || rate <= 0) return 0;
  return Math.min(100, rate * 100);
}
