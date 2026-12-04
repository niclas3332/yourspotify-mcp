import type { DateId } from "@/api/types";
import { EmptyState } from "@/components/States";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import type { Interval } from "@/lib/intervals";
import { buildXYData, formatBucketLong } from "@/lib/stats";
import { ChartCard } from "./chart-kit";
import { TimeSeriesChart } from "./TimeSeriesChart";

interface Props<R extends { _id: DateId | null }> {
  title: string;
  description?: string;
  /** Query key part, e.g. "songs-per". */
  queryKey: string;
  fetch: (interval: Interval) => Promise<R[]>;
  /** Plotted value of a row (null = skip the row). */
  value: (row: R) => number | null;
  valueFormat: (v: number) => string;
  valueLabel: string;
  yFormat?: (v: number) => string;
  /** Only buckets with data (averages), no zero filling. */
  doNotFill?: boolean;
  domain?: [number | "auto" | "dataMin", number | "auto" | "dataMax"];
  className?: string;
}

/** A grouped stat of the global interval (timesplit buckets) as one line. */
export function IntervalLineCard<R extends { _id: DateId | null }>({
  title,
  description,
  queryKey,
  fetch,
  value,
  valueFormat,
  valueLabel,
  yFormat,
  doNotFill,
  domain,
  className,
}: Props<R>) {
  const q = useIntervalQuery([queryKey, "per"], (i) => fetch(i));
  const rows = q.data ?? [];
  // Grouped by "all" (no date key) cannot be plotted over time.
  const ungrouped = rows.length > 0 && rows[0]?._id == null;
  const points = rows.flatMap((r) => {
    const v = value(r);
    return v === null ? [] : [{ _id: r._id, value: v }];
  });
  const data = ungrouped
    ? []
    : buildXYData(points, q.interval.start, q.interval.end, doNotFill);
  const hasValue = data.some((d) => d.y !== 0);

  return (
    <ChartCard
      title={title}
      description={description}
      className={className}
      loading={q.isLoading}
      error={q.error}
      onRetry={q.refetch}
      stale={q.stale}
      empty={
        !q.isLoading && !q.error && (data.length === 0 || !hasValue) ? (
          <EmptyState title="Keine Daten in diesem Zeitraum">
            {ungrouped
              ? "Für diesen Zeitraum gibt es keinen Verlauf."
              : "Wähle einen anderen Zeitraum oder höre ein paar Songs."}
          </EmptyState>
        ) : undefined
      }
      table={{
        columns: ["Zeitraum", valueLabel],
        rows: data.map((d) => [
          formatBucketLong(d.date, d.precision),
          valueFormat(d.y),
        ]),
      }}
    >
      <TimeSeriesChart
        data={data}
        valueFormat={valueFormat}
        valueLabel={valueLabel}
        yFormat={yFormat}
        domain={domain}
      />
    </ChartCard>
  );
}
