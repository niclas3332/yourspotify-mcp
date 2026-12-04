import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
  type TooltipContentProps,
} from "recharts";
import { api } from "@/api/endpoints";
import type { DateId, MostListenedArtistItem } from "@/api/types";
import { EmptyState } from "@/components/States";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { formatPercent } from "@/lib/format";
import {
  fillBuckets,
  formatBucketLong,
  formatBucketShort,
  type SeriesPoint,
} from "@/lib/stats";
import {
  ChartCard,
  Legend,
  TooltipBox,
  axisProps,
  useChartColors,
} from "./chart-kit";

/** Named artists before the rest folds into "Andere" (palette has 8 slots, one goes to "Andere"). */
const TOP = 7;
const OTHER_KEY = "other";

interface Series {
  key: string;
  label: string;
  color: string;
}

type Point = SeriesPoint & Record<string, number>;

/** Top artists over all buckets, then per bucket the share (in %) of each top artist and of the rest. */
function buildDistribution(
  rows: MostListenedArtistItem[],
  start: Date,
  end: Date,
) {
  const totals = new Map<string, { name: string; total: number }>();
  for (const r of rows) {
    r.artists.forEach((a, i) => {
      const cur = totals.get(a.id) ?? { name: a.name, total: 0 };
      cur.total += r.counts[i] ?? 0;
      totals.set(a.id, cur);
    });
  }
  const ranked = [...totals.entries()].sort((a, b) => b[1].total - a[1].total);
  const top = ranked.slice(0, TOP).map(([id, v]) => ({ id, name: v.name }));
  const hasOther = ranked.length > TOP;

  const topIds = new Set(top.map((t) => t.id));
  const keys = [...topIds, ...(hasOther ? [OTHER_KEY] : [])];
  const defaults = Object.fromEntries(keys.map((k) => [k, 0])) as Record<
    string,
    number
  >;
  const dated = rows.filter(
    (r): r is MostListenedArtistItem & { _id: DateId } => r._id != null,
  );
  const data = fillBuckets(
    dated.map((r) => {
      const sum = r.counts.reduce((a, c) => a + c, 0);
      const values: Record<string, number> = { ...defaults };
      if (sum > 0) {
        let named = 0;
        r.artists.forEach((a, i) => {
          if (!topIds.has(a.id)) return;
          const share = ((r.counts[i] ?? 0) / sum) * 100;
          values[a.id] = share;
          named += share;
        });
        if (hasOther) values[OTHER_KEY] = Math.max(0, 100 - named);
      }
      return { _id: r._id, values };
    }),
    start,
    end,
    defaults,
  ) as Point[];
  return { top, hasOther, data };
}

/** Share of the top artists per time bucket (most_listened_artist), stacked to 100 %. */
export function ArtistDistributionChart({ className }: { className?: string }) {
  const colors = useChartColors();
  const q = useIntervalQuery(["most-listened-artist"], (i) =>
    api.mostListenedArtist(i.start, i.end, i.timesplit),
  );
  const rows = q.data ?? [];
  const ungrouped = rows.length > 0 && rows[0]?._id == null;
  const { top, hasOther, data } = ungrouped
    ? { top: [], hasOther: false, data: [] as Point[] }
    : buildDistribution(rows, q.interval.start, q.interval.end);

  const series: Series[] = [
    ...top.map((t, i) => ({
      key: t.id,
      label: t.name,
      color: colors.series[i] ?? colors.other,
    })),
    ...(hasOther
      ? [{ key: OTHER_KEY, label: "Andere", color: colors.other }]
      : []),
  ];
  const ax = axisProps(colors);

  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as Point | undefined;
    if (!active || !p) return null;
    // Top of the stack first, like the chart reads from top to bottom.
    const tipRows = [...series]
      .reverse()
      .filter((s) => (p[s.key] ?? 0) > 0)
      .map((s) => ({
        color: s.color,
        value: formatPercent(p[s.key] ?? 0, 1),
        label: s.label,
      }));
    return (
      <TooltipBox
        title={formatBucketLong(p.date, p.precision)}
        rows={
          tipRows.length > 0
            ? tipRows
            : [{ value: "–", label: "Nichts gehört" }]
        }
      />
    );
  };

  return (
    <ChartCard
      title="Artist-Verteilung"
      description="Anteil deiner meistgehörten Artists je Zeitabschnitt"
      className={className}
      loading={q.isLoading}
      error={q.error}
      onRetry={q.refetch}
      stale={q.stale}
      empty={
        !q.isLoading && !q.error && series.length === 0 ? (
          <EmptyState title="Keine Daten in diesem Zeitraum">
            {ungrouped
              ? "Für diesen Zeitraum gibt es keinen Verlauf."
              : "Hier siehst du, wie sich deine Artists über die Zeit verteilen."}
          </EmptyState>
        ) : undefined
      }
      legend={
        series.length >= 2 ? (
          <Legend
            items={series.map((s) => ({ color: s.color, label: s.label }))}
          />
        ) : undefined
      }
      table={{
        columns: ["Zeitraum", ...series.map((s) => s.label)],
        rows: data.map((d) => [
          formatBucketLong(d.date, d.precision),
          ...series.map((s) => formatPercent(d[s.key] ?? 0, 1)),
        ]),
      }}
      height={280}
    >
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart
          data={data}
          margin={{ top: 8, right: 12, bottom: 0, left: 0 }}
          accessibilityLayer
        >
          <CartesianGrid vertical={false} stroke={colors.grid} />
          <XAxis
            dataKey="x"
            {...ax}
            minTickGap={24}
            tickFormatter={(x: number) => {
              const p = data.find((d) => d.x === x);
              return p ? formatBucketShort(p.date, p.precision) : "";
            }}
          />
          <YAxis
            {...ax}
            axisLine={false}
            width={48}
            domain={[0, 100]}
            ticks={[0, 25, 50, 75, 100]}
            tickFormatter={(v: number) => `${v} %`}
          />
          <Tooltip
            content={renderTooltip}
            cursor={{ stroke: colors.axis, strokeWidth: 1 }}
            isAnimationActive={false}
          />
          {series.map((s) => (
            <Area
              key={s.key}
              type="linear"
              dataKey={s.key}
              name={s.label}
              stackId="share"
              stroke={colors.surface}
              strokeWidth={1.5}
              fill={s.color}
              fillOpacity={0.9}
              dot={false}
              activeDot={false}
              isAnimationActive={false}
            />
          ))}
        </AreaChart>
      </ResponsiveContainer>
    </ChartCard>
  );
}
