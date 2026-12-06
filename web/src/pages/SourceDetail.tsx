import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router";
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
import { ArrowLeft, ExternalLink, Info, Waypoints } from "lucide-react";
import { api } from "@/api/endpoints";
import type {
  SourceDetailResponse,
  SourceSong,
  SourceSplit,
} from "@/api/types";
import {
  ChartCard,
  TooltipBox,
  axisProps,
  useChartColors,
} from "@/components/charts/chart-kit";
import { Cover, PlayCover } from "@/components/Cover";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { StatTile } from "@/components/StatTile";
import { EmptyState, ErrorState } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Segmented } from "@/pages/settings/parts";
import { useApp } from "@/context/app-context";
import { dayToLocalDate } from "@/lib/calendar";
import { DateFormatter, relativeTime } from "@/lib/date";
import {
  formatCompact,
  formatDuration,
  formatNumber,
  formatRatio,
  imageFromUrl,
} from "@/lib/format";
import { intervalKey } from "@/lib/intervals";
import {
  defaultSplit,
  fillTimeline,
  skipRateText,
  sourceLink,
  sourceName,
  typeLabel,
} from "@/lib/sources";
import { formatBucketLong, formatBucketShort } from "@/lib/stats";
import { cn } from "@/lib/utils";

const NB = 100;

const SPLITS: SourceSplit[] = ["day", "week", "month", "year"];

function isSplit(v: string | null): v is SourceSplit {
  return v === "day" || v === "week" || v === "month" || v === "year";
}

/** Details of one listening source (/sources/detail?uri=…): plays, songs, skips. */
export default function SourceDetail() {
  const { t } = useTranslation("sources");
  const { interval } = useApp();
  const [params, setParams] = useSearchParams();
  const uri = params.get("uri") ?? "";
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
    queryKey: ["source-detail", uri, intervalKey(interval), split, NB],
    queryFn: () =>
      api.sourceDetail(uri, interval.start, interval.end, split, NB),
    placeholderData: keepPreviousData,
    enabled: uri !== "",
  });
  const data = q.data;
  const src = data?.source;
  const name = src ? sourceName(src) : t("detail.source");
  const link = src ? sourceLink(src) : null;
  const back = `/sources${fromUrl ? `?split=${fromUrl}` : ""}`;

  return (
    <>
      <PageHeader
        title={name}
        leading={src && <SourceIcon src={src} size={64} />}
        subtitle={
          src &&
          (name === typeLabel(src.type)
            ? t("detail.source")
            : t("detail.typeSource", { type: typeLabel(src.type) }))
        }
        actions={
          <div className="flex flex-wrap gap-2">
            <Button asChild variant="outline" size="sm">
              <Link to={back}>
                <ArrowLeft className="mr-1.5 size-4" aria-hidden />
                {t("detail.allSources")}
              </Link>
            </Button>
            {link && (
              <Button asChild variant="outline" size="sm">
                {link.external ? (
                  <a href={link.href} target="_blank" rel="noreferrer">
                    <ExternalLink className="mr-1.5 size-4" aria-hidden />
                    {t("detail.openInSpotify")}
                  </a>
                ) : (
                  <Link to={link.href}>
                    {src?.type === "artist"
                      ? t("detail.artistStats")
                      : t("detail.albumStats")}
                  </Link>
                )}
              </Button>
            )}
          </div>
        }
      />

      {uri === "" && (
        <Panel>
          <EmptyState title={t("detail.noneSelected.title")}>
            {t("detail.noneSelected.text")}
          </EmptyState>
        </Panel>
      )}
      {q.error && !data && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {q.isLoading && <LoadingState />}

      {data && (
        <div
          className={cn(
            "grid gap-6 transition-opacity",
            q.isPlaceholderData && "opacity-60",
          )}
        >
          {data.contextSince && (
            <p className="bg-muted text-muted-foreground flex items-start gap-2 rounded-lg px-4 py-2.5 text-sm">
              <Info className="mt-0.5 size-4 shrink-0" aria-hidden />
              <span>
                {t("detail.since", {
                  date: DateFormatter.longDate(new Date(data.contextSince)),
                })}
              </span>
            </p>
          )}
          <Tiles data={data} />
          {data.source.count === 0 && data.source.events === 0 ? (
            <Panel>
              <EmptyState title={t("detail.emptyPeriod.title")}>
                {t("detail.emptyPeriod.text")}
              </EmptyState>
            </Panel>
          ) : (
            <>
              <div className="grid gap-6 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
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
                <HoursChart hours={data.hours} />
              </div>
              <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
                <Panel
                  title={t("detail.songs.title")}
                  description={
                    data.songs.length >= NB
                      ? t("detail.songs.descriptionLimited", { nb: NB })
                      : t("detail.songs.description")
                  }
                  bodyClassName="px-2 sm:px-3"
                >
                  {data.songs.length === 0 ? (
                    <EmptyState title={t("detail.songs.empty")} />
                  ) : (
                    <SongList songs={data.songs} />
                  )}
                </Panel>
                <div className="grid gap-6">
                  <Panel
                    title={t("detail.mostSkipped.title")}
                    description={t("detail.mostSkipped.description")}
                    bodyClassName="px-2 sm:px-3"
                  >
                    {data.mostSkipped.length === 0 ? (
                      <EmptyState title={t("detail.mostSkipped.empty.title")}>
                        {t("detail.mostSkipped.empty.text")}
                      </EmptyState>
                    ) : (
                      <SongList songs={data.mostSkipped} skipFirst />
                    )}
                  </Panel>
                  {data.artists.length > 0 && <Artists data={data} />}
                </div>
              </div>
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

function SourceIcon({
  src,
  size,
}: {
  src: SourceDetailResponse["source"];
  size: number;
}) {
  if (src.type === "none" || !src.image)
    return (
      <span
        className="bg-muted text-muted-foreground flex shrink-0 items-center justify-center rounded-[6px]"
        style={{ width: size, height: size }}
        aria-hidden
      >
        <Waypoints style={{ width: size * 0.4, height: size * 0.4 }} />
      </span>
    );
  return (
    <Cover
      images={imageFromUrl(src.image)}
      size={size}
      kind={src.type === "artist" ? "artist" : "album"}
    />
  );
}

function Tiles({ data }: { data: SourceDetailResponse }) {
  const { t } = useTranslation("sources");
  const s = data.source;
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatTile
        label={t("detail.tiles.plays")}
        value={formatNumber(s.count)}
        secondary={t("detail.tiles.share", { share: formatRatio(s.share, 1) })}
      />
      <StatTile
        label={t("detail.tiles.listeningTime")}
        value={formatDuration(s.durationMs)}
      />
      <StatTile
        label={t("detail.tiles.songs")}
        value={formatNumber(data.tracks)}
        secondary={
          data.lastPlayedAt
            ? t("detail.lastPlayed", {
                time: relativeTime(new Date(data.lastPlayedAt)),
              })
            : undefined
        }
      />
      <StatTile
        label={t("detail.tiles.skipRate")}
        value={s.events > 0 ? formatRatio(s.skips / s.events, 0) : "–"}
        secondary={
          s.events > 0
            ? t("detail.skippedOf", {
                skips: formatNumber(s.skips),
                total: formatNumber(s.events),
              })
            : t("detail.tiles.notMeasured")
        }
      />
    </div>
  );
}

function TimelineChart({
  data,
  split,
}: {
  data: SourceDetailResponse;
  split: SourceSplit;
}) {
  const { t } = useTranslation("sources");
  const colors = useChartColors();
  const ax = axisProps(colors);
  const rows = fillTimeline(
    data.timeline.map((t) => ({ date: t.date, counts: { plays: t.count } })),
    split,
  ).map((t) => ({ date: t.date, plays: t.counts.plays ?? 0 }));
  const label = (date: string, long: boolean) => {
    const d = dayToLocalDate(date);
    return long ? formatBucketLong(d, split) : formatBucketShort(d, split);
  };
  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as (typeof rows)[number] | undefined;
    if (!active || !p) return null;
    return (
      <TooltipBox
        title={
          split === "week"
            ? t("chart.weekFrom", { date: label(p.date, true) })
            : label(p.date, true)
        }
        rows={[
          {
            color: colors.series[0],
            value: formatNumber(p.plays),
            label: t("chart.plays"),
          },
        ]}
      />
    );
  };
  return (
    <ChartCard
      title={t("detail.timeline.title")}
      description={t("detail.timeline.description")}
      height={260}
      empty={
        rows.length === 0 ? <EmptyState title={t("chart.empty")} /> : undefined
      }
      table={{
        columns: [t("chart.period"), t("chart.plays")],
        rows: rows.map((r) => [label(r.date, true), formatNumber(r.plays)]),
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
          <Bar
            dataKey="plays"
            name={t("chart.plays")}
            fill={colors.series[0]}
            maxBarSize={28}
            radius={[3, 3, 0, 0]}
            isAnimationActive={false}
          />
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  );
}

function HoursChart({ hours }: { hours: number[] }) {
  const { t } = useTranslation("sources");
  const colors = useChartColors();
  const ax = axisProps(colors);
  const rows = hours.map((plays, hour) => ({ hour, plays }));
  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as (typeof rows)[number] | undefined;
    if (!active || !p) return null;
    return (
      <TooltipBox
        title={t("detail.hours.range", { hour: p.hour })}
        rows={[
          {
            color: colors.series[0],
            value: formatNumber(p.plays),
            label: t("chart.plays"),
          },
        ]}
      />
    );
  };
  return (
    <ChartCard
      title={t("detail.hours.title")}
      description={t("detail.hours.description")}
      height={260}
      empty={
        hours.every((h) => h === 0) ? (
          <EmptyState title={t("detail.hours.empty")} />
        ) : undefined
      }
      table={{
        columns: [t("detail.hours.hour"), t("chart.plays")],
        rows: rows.map((r) => [`${r.hour}:00`, formatNumber(r.plays)]),
      }}
      className="min-w-0"
    >
      <ResponsiveContainer width="100%" height="100%">
        <BarChart
          data={rows}
          margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
          barCategoryGap="15%"
          accessibilityLayer
        >
          <CartesianGrid vertical={false} stroke={colors.grid} />
          <XAxis
            dataKey="hour"
            {...ax}
            interval={2}
            tickFormatter={(h: number) => `${h}`}
          />
          <YAxis
            {...ax}
            axisLine={false}
            width={36}
            tickFormatter={formatCompact}
            allowDecimals={false}
          />
          <Tooltip
            content={renderTooltip}
            cursor={{ fill: colors.grid }}
            isAnimationActive={false}
          />
          <Bar
            dataKey="plays"
            name={t("chart.plays")}
            fill={colors.series[0]}
            radius={[3, 3, 0, 0]}
            isAnimationActive={false}
          />
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  );
}

/** Songs with plays and skips from the source; skipFirst = skip rate as main number. */
function SongList({
  songs,
  skipFirst = false,
}: {
  songs: SourceSong[];
  skipFirst?: boolean;
}) {
  const { t } = useTranslation("sources");
  return (
    <ol className="grid grid-cols-[minmax(0,1fr)] gap-0.5">
      {songs.map((s, i) => {
        const name = s.track?.name ?? s.trackId;
        const skips = skipRateText(s.skips, s.events);
        return (
          <li
            key={s.trackId}
            className="hover:bg-accent/60 flex items-center gap-3 rounded-lg px-2 py-1.5"
          >
            <span className="text-muted-foreground tabular w-6 shrink-0 text-right text-sm">
              {i + 1}
            </span>
            <PlayCover
              trackId={s.trackId}
              trackName={name}
              images={s.album?.images}
              size={40}
            />
            <div className="min-w-0 flex-1">
              <span className="block truncate font-medium">
                <Link
                  to={`/song/${encodeURIComponent(s.trackId)}`}
                  className="hover:underline"
                >
                  {name}
                </Link>
              </span>
              <span className="text-muted-foreground block truncate text-sm">
                {s.track?.artists.join(", ") ?? s.artist?.name ?? ""}
              </span>
            </div>
            <div className="shrink-0 text-right">
              {skipFirst ? (
                <>
                  <span className="tabular block text-sm font-medium">
                    {formatRatio(s.skips / Math.max(1, s.events), 0)}
                  </span>
                  <span className="tabular text-muted-foreground block text-xs">
                    {t("detail.skippedOf", { skips: s.skips, total: s.events })}
                  </span>
                </>
              ) : (
                <>
                  <span className="tabular block text-sm font-medium">
                    {t("playsExact", {
                      count: s.plays,
                      n: formatNumber(s.plays),
                    })}
                  </span>
                  <span className="tabular text-muted-foreground block text-xs">
                    {skips ??
                      (s.lastPlayedAt
                        ? t("detail.lastPlayed", {
                            time: relativeTime(new Date(s.lastPlayedAt)),
                          })
                        : "")}
                  </span>
                </>
              )}
            </div>
          </li>
        );
      })}
    </ol>
  );
}

function Artists({ data }: { data: SourceDetailResponse }) {
  const { t } = useTranslation("sources");
  return (
    <Panel
      title={t("detail.artists.title")}
      description={t("detail.artists.description")}
      bodyClassName="px-2 sm:px-3"
    >
      <ol className="grid grid-cols-[minmax(0,1fr)] gap-0.5">
        {data.artists.map((a, i) => (
          <li
            key={a.artist.id}
            className="hover:bg-accent/60 flex items-center gap-3 rounded-lg px-2 py-1.5"
          >
            <span className="text-muted-foreground tabular w-6 shrink-0 text-right text-sm">
              {i + 1}
            </span>
            <PlayCover
              trackId={a.artist.id}
              trackName={a.artist.name}
              images={a.artist.images}
              size={36}
              kind="artist"
            />
            <span className="min-w-0 flex-1 truncate font-medium">
              <Link
                to={`/artist/${encodeURIComponent(a.artist.id)}`}
                className="hover:underline"
              >
                {a.artist.name}
              </Link>
            </span>
            <span className="tabular text-muted-foreground shrink-0 text-sm">
              {t("plays", { count: a.plays, n: formatNumber(a.plays) })}
            </span>
          </li>
        ))}
      </ol>
    </Panel>
  );
}
