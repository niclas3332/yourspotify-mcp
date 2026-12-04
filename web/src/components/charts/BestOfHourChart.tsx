import { useState } from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
  type TooltipContentProps,
} from "recharts";
import { api } from "@/api/endpoints";
import type { HourRepartitionItem } from "@/api/types";
import { EmptyState } from "@/components/States";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { DateFormatter } from "@/lib/date";
import { formatPercent } from "@/lib/format";
import type { Interval } from "@/lib/intervals";
import {
  ChartCard,
  Legend,
  TooltipBox,
  axisProps,
  useChartColors,
} from "./chart-kit";

type Kind = "artists" | "albums" | "songs";
type Row = HourRepartitionItem<{ name: string }>;

const KINDS: { value: Kind; label: string; title: string }[] = [
  { value: "artists", label: "Artists", title: "Beste Artists pro Stunde" },
  { value: "albums", label: "Alben", title: "Beste Alben pro Stunde" },
  { value: "songs", label: "Songs", title: "Beste Songs pro Stunde" },
];

const FETCH: Record<Kind, (i: Interval) => Promise<Row[]>> = {
  artists: (i) => api.bestArtistsOfHour(i.start, i.end),
  albums: (i) => api.bestAlbumsOfHour(i.start, i.end),
  songs: (i) => api.bestSongsOfHour(i.start, i.end),
};

const TOP = 7;
const OTHER_KEY = "other";

type Point = { hour: number; total: number } & Record<string, number>;

/** Top items over all hours; per hour the share (in %) of each top item and of the rest. */
function buildHours(rows: Row[]) {
  const totals = new Map<string, number>();
  const names = new Map<string, string>();
  for (const r of rows) {
    for (const it of r.items) {
      totals.set(it.itemId, (totals.get(it.itemId) ?? 0) + it.total);
      const name = r.full_items[it.itemId]?.name;
      if (name && !names.has(it.itemId)) names.set(it.itemId, name);
    }
  }
  const top = [...totals.entries()]
    .sort((a, b) => b[1] - a[1])
    .slice(0, TOP)
    .map(([id]) => ({ id, name: names.get(id) ?? "Unbekannt" }));
  const topIds = new Set(top.map((t) => t.id));

  let hasOther = false;
  const data: Point[] = Array.from({ length: 24 }, (_, hour) => {
    const r = rows.find((x) => x.hour === hour);
    const point: Point = { hour, total: r?.total ?? 0 } as Point;
    for (const t of top) point[t.id] = 0;
    point[OTHER_KEY] = 0;
    if (!r || r.total <= 0) return point;
    let named = 0;
    for (const it of r.items) {
      if (!topIds.has(it.itemId)) continue;
      const share = (it.total / r.total) * 100;
      point[it.itemId] = share;
      named += share;
    }
    // Float noise below 0.05 % is not a real "Andere" share.
    const rest = 100 - named < 0.05 ? 0 : 100 - named;
    point[OTHER_KEY] = rest;
    if (rest > 0) hasOther = true;
    return point;
  });
  return { top, hasOther, data };
}

/** Per hour of day, which artists/albums/songs make up the listening (top/hour-repartition), stacked to 100 %. */
export function BestOfHourChart({ className }: { className?: string }) {
  const colors = useChartColors();
  const [kind, setKind] = useState<Kind>("artists");
  const meta = KINDS.find((k) => k.value === kind) ?? KINDS[0]!;
  const q = useIntervalQuery(["hour-repartition", kind], (i) => FETCH[kind](i));
  const { top, hasOther, data } = buildHours(q.data ?? []);

  const series = [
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
  const hourLabel = (h: number) =>
    `${DateFormatter.hourOfDay(h)} bis ${DateFormatter.hourOfDay((h + 1) % 24)}`;

  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as Point | undefined;
    if (!active || !p) return null;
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
        title={hourLabel(p.hour)}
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
      title={meta.title}
      description="Anteil am Hören je Uhrzeit"
      className={className}
      actions={
        <Select value={kind} onValueChange={(v) => setKind(v as Kind)}>
          <SelectTrigger
            size="sm"
            className="h-8 w-28"
            aria-label="Art auswählen"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper" align="end">
            {KINDS.map((k) => (
              <SelectItem key={k.value} value={k.value}>
                {k.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      }
      loading={q.isLoading}
      error={q.error}
      onRetry={q.refetch}
      stale={q.stale}
      empty={
        !q.isLoading && !q.error && series.length === 0 ? (
          <EmptyState title="Keine Daten in diesem Zeitraum">
            Hier siehst du, welche {meta.label} du zu welcher Uhrzeit hörst.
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
        columns: ["Uhrzeit", ...series.map((s) => s.label)],
        rows: data.map((d) => [
          hourLabel(d.hour),
          ...series.map((s) => formatPercent(d[s.key] ?? 0, 1)),
        ]),
      }}
      height={280}
    >
      <ResponsiveContainer width="100%" height="100%">
        <BarChart
          data={data}
          margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
          barCategoryGap={2}
          accessibilityLayer
        >
          <CartesianGrid vertical={false} stroke={colors.grid} />
          <XAxis
            dataKey="hour"
            {...ax}
            interval="preserveStartEnd"
            minTickGap={12}
            tickFormatter={(h: number) =>
              DateFormatter.hourOfDay(h).replace(/:00$/, "")
            }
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
            cursor={{ fill: colors.grid, opacity: 0.6 }}
            isAnimationActive={false}
          />
          {series.map((s) => (
            <Bar
              key={s.key}
              dataKey={s.key}
              name={s.label}
              stackId="share"
              fill={s.color}
              stroke={colors.surface}
              strokeWidth={1}
              maxBarSize={24}
              isAnimationActive={false}
            />
          ))}
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  );
}
