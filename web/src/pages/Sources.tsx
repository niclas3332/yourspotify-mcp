import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router";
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
import { ChevronRight, Info, Waypoints } from "lucide-react";
import { Link } from "react-router";
import { api } from "@/api/endpoints";
import type { SourceSplit, SourcesResponse } from "@/api/types";
import {
  ChartCard,
  Legend,
  TooltipBox,
  axisProps,
  useChartColors,
} from "@/components/charts/chart-kit";
import { Cover } from "@/components/Cover";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { StatTile } from "@/components/StatTile";
import { EmptyState, ErrorState } from "@/components/States";
import { Skeleton } from "@/components/ui/skeleton";
import { Segmented } from "@/pages/settings/parts";
import { useApp } from "@/context/app-context";
import { dayToLocalDate } from "@/lib/calendar";
import { DateFormatter } from "@/lib/date";
import {
  formatCompact,
  formatNumber,
  formatRatio,
  imageFromUrl,
} from "@/lib/format";
import { intervalKey } from "@/lib/intervals";
import {
  defaultSplit,
  fillTimeline,
  presentTypes,
  skipRateText,
  sourceDetailHref,
  sourceName,
  timelineRows,
  typeLabel,
  typeShare,
  typeSlot,
} from "@/lib/sources";
import { formatBucketLong, formatBucketShort } from "@/lib/stats";
import { cn } from "@/lib/utils";

const NB = 30;

const SPLITS: SourceSplit[] = ["day", "week", "month", "year"];

function isSplit(v: string | null): v is SourceSplit {
  return v === "day" || v === "week" || v === "month" || v === "year";
}

/** CSS colour of a type (fixed slot per type, unknown types get the "Andere" colour). */
function typeColor(type: string): string {
  const slot = typeSlot(type);
  return slot < 0 ? "var(--series-other)" : `var(--series-${slot + 1})`;
}

export default function Sources() {
  const { t } = useTranslation("sources");
  const { interval } = useApp();
  const [params, setParams] = useSearchParams();
  const fromUrl = params.get("split");
  const split: SourceSplit = isSplit(fromUrl)
    ? fromUrl
    : defaultSplit(interval.start, interval.end);
  const setSplit = (v: SourceSplit) => {
    const next = new URLSearchParams(params);
    next.set("split", v);
    setParams(next, { replace: true });
  };

  const q = useQuery({
    queryKey: ["sources", intervalKey(interval), split, NB],
    queryFn: () => api.sources(interval.start, interval.end, split, NB),
    placeholderData: keepPreviousData,
  });
  const data = q.data;
  const stale = q.isPlaceholderData;

  return (
    <>
      <PageHeader title={t("title")} subtitle={t("subtitle")} />

      {q.error && !data && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}

      {q.isLoading && <LoadingState />}

      {data && data.contextSince === null && (
        <Panel>
          <EmptyState
            icon={<Waypoints className="size-6" />}
            title={t("collecting.title")}
          >
            {t("collecting.text")}
          </EmptyState>
        </Panel>
      )}

      {data && data.contextSince !== null && (
        <div
          className={cn("grid gap-6 transition-opacity", stale && "opacity-60")}
        >
          <p className="bg-muted text-muted-foreground flex items-start gap-2 rounded-lg px-4 py-2.5 text-sm">
            <Info className="mt-0.5 size-4 shrink-0" aria-hidden />
            <span>
              {t("since", {
                date: DateFormatter.longDate(new Date(data.contextSince)),
              })}
            </span>
          </p>

          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatTile
              label={t("stats.known")}
              value={formatNumber(data.totals.known)}
              secondary={t("stats.ofPlays", {
                n: formatNumber(data.totals.plays),
              })}
            />
            <StatTile
              label={t("stats.fromCollection")}
              value={formatRatio(typeShare(data, "collection"), 0)}
            />
            <StatTile
              label={t("stats.fromPlaylists")}
              value={formatRatio(typeShare(data, "playlist"), 0)}
            />
            <StatTile
              label={t("stats.unknown")}
              value={formatNumber(data.totals.unknown)}
              secondary={t("stats.unknownHint")}
            />
          </div>

          {data.totals.known === 0 ? (
            <Panel>
              <EmptyState title={t("noKnown.title")}>
                {t("noKnown.text")}
              </EmptyState>
            </Panel>
          ) : (
            <>
              <div className="grid gap-6 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
                <TypeDistribution data={data} />
                <div className="grid min-w-0 gap-3">
                  <div className="flex flex-wrap items-center justify-end gap-x-3 gap-y-1">
                    <span className="text-muted-foreground text-sm" aria-hidden>
                      {t("split.label")}
                    </span>
                    <Segmented
                      label={t("split.ariaLabel")}
                      value={split}
                      options={SPLITS.map((v) => ({
                        value: v,
                        label: t(`split.${v}`),
                      }))}
                      onChange={setSplit}
                    />
                  </div>
                  <TimelineChart data={data} split={split} />
                </div>
              </div>
              <TopSources data={data} split={split} />
            </>
          )}
        </div>
      )}
    </>
  );
}

function LoadingState() {
  return (
    <div className="grid gap-6" aria-hidden>
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className="h-32 rounded-xl" />
        ))}
      </div>
      <Skeleton className="h-80 rounded-xl" />
    </div>
  );
}

/** Share per type as horizontal bars (sorted by count, as the server sends it). */
function TypeDistribution({ data }: { data: SourcesResponse }) {
  const { t } = useTranslation("sources");
  const rows = data.byType.filter((b) => b.count > 0);
  return (
    <Panel
      title={t("distribution.title")}
      description={t("distribution.description")}
    >
      <ul className="grid gap-3" aria-label={t("distribution.title")}>
        {rows.map((b) => {
          const share = data.totals.known > 0 ? b.count / data.totals.known : 0;
          return (
            <li key={b.type} className="grid gap-1">
              <div className="flex items-baseline justify-between gap-3 text-sm">
                <span className="flex min-w-0 items-center gap-2">
                  <span
                    className="size-2.5 shrink-0 rounded-[3px]"
                    style={{ background: typeColor(b.type) }}
                    aria-hidden
                  />
                  <span className="truncate font-medium">
                    {typeLabel(b.type)}
                  </span>
                </span>
                <span className="tabular text-muted-foreground shrink-0">
                  {formatNumber(b.count)} ·{" "}
                  <span className="text-foreground font-medium">
                    {formatRatio(share, 0)}
                  </span>
                </span>
              </div>
              <div
                className="bg-muted h-2 overflow-hidden rounded-full"
                aria-hidden
              >
                <div
                  className="h-full rounded-full"
                  style={{
                    width: `${share * 100}%`,
                    background: typeColor(b.type),
                  }}
                />
              </div>
            </li>
          );
        })}
      </ul>
    </Panel>
  );
}

/** Stacked bars per period, one segment per type. */
function TimelineChart({
  data,
  split,
}: {
  data: SourcesResponse;
  split: SourceSplit;
}) {
  const { t } = useTranslation("sources");
  const colors = useChartColors();
  const ax = axisProps(colors);
  const types = presentTypes(data);
  const rows = timelineRows(fillTimeline(data.timeline, split), types);
  const label = (date: string, long: boolean) => {
    const d = dayToLocalDate(date);
    return long ? formatBucketLong(d, split) : formatBucketShort(d, split);
  };

  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as (typeof rows)[number] | undefined;
    if (!active || !p) return null;
    const tipRows = [...types]
      .reverse()
      .filter((type) => Number(p[type] ?? 0) > 0)
      .map((type) => ({
        color: typeColor(type),
        value: formatNumber(Number(p[type] ?? 0)),
        label: typeLabel(type),
      }));
    return (
      <TooltipBox
        title={
          split === "week"
            ? t("chart.weekFrom", { date: label(p.date, true) })
            : label(p.date, true)
        }
        rows={
          tipRows.length > 0
            ? tipRows
            : [{ value: "–", label: t("chart.noPlays") }]
        }
      />
    );
  };

  return (
    <ChartCard
      title={t("chart.byTypeTitle")}
      description={t("chart.byTypeDescription")}
      height={280}
      empty={
        rows.length === 0 ? <EmptyState title={t("chart.empty")} /> : undefined
      }
      legend={
        types.length >= 2 ? (
          <Legend
            items={types.map((type) => ({
              color: typeColor(type),
              label: typeLabel(type),
            }))}
          />
        ) : undefined
      }
      table={{
        columns: [t("chart.period"), ...types.map(typeLabel)],
        rows: rows.map((r) => [
          label(r.date, true),
          ...types.map((type) => formatNumber(Number(r[type] ?? 0))),
        ]),
      }}
      className="min-w-0"
    >
      <ResponsiveContainer width="100%" height="100%">
        <BarChart
          data={rows}
          margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
          barCategoryGap="20%"
          accessibilityLayer
        >
          <CartesianGrid vertical={false} stroke={colors.grid} />
          <XAxis
            dataKey="date"
            {...ax}
            minTickGap={16}
            tickFormatter={(d: string) => label(d, false)}
          />
          <YAxis
            {...ax}
            axisLine={false}
            width={44}
            tickFormatter={formatCompact}
            allowDecimals={false}
          />
          <Tooltip
            content={renderTooltip}
            cursor={{ fill: colors.grid }}
            isAnimationActive={false}
          />
          {types.map((type) => (
            <Bar
              key={type}
              dataKey={type}
              name={typeLabel(type)}
              stackId="types"
              fill={typeColor(type)}
              stroke={colors.surface}
              strokeWidth={1}
              maxBarSize={28}
              isAnimationActive={false}
            />
          ))}
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  );
}

/** Top sources by plays, with the skip rate measured in that source. */
function TopSources({
  data,
  split,
}: {
  data: SourcesResponse;
  split: SourceSplit;
}) {
  const { t } = useTranslation("sources");
  return (
    <Panel
      title={t("top.title")}
      description={t("top.description")}
      bodyClassName="px-2 sm:px-3"
    >
      {data.sources.length === 0 ? (
        <EmptyState title={t("top.empty")} />
      ) : (
        <ol className="grid grid-cols-[minmax(0,1fr)] gap-0.5">
          {data.sources.map((s, i) => {
            const name = sourceName(s);
            const skips = skipRateText(s.skips, s.events);
            const href = sourceDetailHref(s.uri, split);
            return (
              <li key={`${s.uri}-${i}`}>
                <Link
                  to={href}
                  className="hover:bg-accent/60 focus-visible:ring-ring flex items-center gap-3 rounded-lg px-2 py-2 outline-none focus-visible:ring-2"
                >
                  <span className="text-muted-foreground tabular w-6 shrink-0 text-right text-sm">
                    {i + 1}
                  </span>
                  {s.type === "none" || !s.image ? (
                    <span
                      className="bg-muted flex size-10 shrink-0 items-center justify-center rounded-[6px]"
                      style={{ color: typeColor(s.type) }}
                      aria-hidden
                    >
                      <Waypoints className="size-4" />
                    </span>
                  ) : (
                    <Cover
                      images={imageFromUrl(s.image)}
                      size={40}
                      kind={s.type === "artist" ? "artist" : "album"}
                    />
                  )}
                  <div className="min-w-0 flex-1">
                    <span className="block truncate font-medium">{name}</span>
                    <span className="text-muted-foreground block truncate text-xs">
                      {[
                        name === typeLabel(s.type) ? null : typeLabel(s.type),
                        skips,
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </div>
                  <div className="shrink-0 text-right">
                    <span className="tabular block text-sm font-medium">
                      {t("plays", { count: s.count, n: formatNumber(s.count) })}
                    </span>
                    <span className="tabular text-muted-foreground block text-xs">
                      {formatRatio(s.share, 1)}
                    </span>
                  </div>
                  <ChevronRight
                    className="text-muted-foreground size-4 shrink-0"
                    aria-hidden
                  />
                </Link>
              </li>
            );
          })}
        </ol>
      )}
    </Panel>
  );
}
