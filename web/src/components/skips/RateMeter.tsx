import { formatRate } from "@/lib/skips";
import { meterWidth } from "./skips-format";

/** Rate as text plus a thin bar (series-1 fill on a muted track). */
export function RateMeter({ rate, label }: { rate: number; label: string }) {
  const text = formatRate(rate);
  return (
    <div className="flex items-center justify-end gap-2">
      <span className="tabular w-12 text-right">{text}</span>
      <span
        className="bg-muted hidden h-1.5 w-20 overflow-hidden rounded-full sm:block"
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(meterWidth(rate))}
        aria-valuetext={text}
      >
        <span
          className="bg-series-1 block h-full rounded-full"
          style={{ width: `${meterWidth(rate)}%` }}
        />
      </span>
    </div>
  );
}
