import { keepPreviousData, useQuery } from "@tanstack/react-query";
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

const SPLITS: { value: SourceSplit; label: string }[] = [
  { value: "day", label: "Tag" },
  { value: "week", label: "Woche" },
  { value: "month", label: "Monat" },
  { value: "year", label: "Jahr" },
];

function isSplit(v: string | null): v is SourceSplit {
  return v === "day" || v === "week" || v === "month" || v === "year";
}

/** Details of one listening source (/sources/detail?uri=…): plays, songs, skips. */
export default function SourceDetail() {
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
  const name = src ? sourceName(src) : "Hörquelle";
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
            ? "Hörquelle"
            : `${typeLabel(src.type)} · Hörquelle`)
        }
        actions={
          <div className="flex flex-wrap gap-2">
            <Button asChild variant="outline" size="sm">
              <Link to={back}>
                <ArrowLeft className="mr-1.5 size-4" aria-hidden />
                Alle Quellen
              </Link>
            </Button>
            {link && (
              <Button asChild variant="outline" size="sm">
                {link.external ? (
                  <a href={link.href} target="_blank" rel="noreferrer">
                    <ExternalLink className="mr-1.5 size-4" aria-hidden />
                    In Spotify öffnen
                  </a>
                ) : (
                  <Link to={link.href}>
                    {src?.type === "artist"
                      ? "Künstler-Statistik"
                      : "Album-Statistik"}
                  </Link>
                )}
              </Button>
            )}
          </div>
        }
      />

      {uri === "" && (
        <Panel>
          <EmptyState title="Keine Quelle gewählt">
            Wähle unter „Hörquellen“ eine Quelle aus.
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
                Die Quelle wird erst seit{" "}
                {DateFormatter.longDate(new Date(data.contextSince))}{" "}
                gespeichert. Ältere und importierte Plays fehlen hier.
              </span>
            </p>
          )}
          <Tiles data={data} />
          {data.source.count === 0 && data.source.events === 0 ? (
            <Panel>
              <EmptyState title="Im gewählten Zeitraum nichts aus dieser Quelle">
                Wähle oben einen anderen Zeitraum.
              </EmptyState>
            </Panel>
          ) : (
            <>
              <div className="grid gap-6 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
                <div className="grid min-w-0 gap-3">
                  <div className="flex flex-wrap items-center justify-end gap-x-3 gap-y-1">
                    <span className="text-muted-foreground text-sm" aria-hidden>
                      Zeitachse
                    </span>
                    <Segmented
                      label="Zeitachse für den Verlauf"
                      value={split}
                      options={SPLITS}
                      onChange={setSplit}
                    />
                  </div>
                  <TimelineChart data={data} split={split} />
                </div>
                <HoursChart hours={data.hours} />
              </div>
              <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
                <Panel
                  title="Songs aus dieser Quelle"
                  description={`Meistgehört zuerst${data.songs.length >= NB ? ` (die ersten ${NB})` : ""}. Skips = übersprungen beim Abspielen aus dieser Quelle.`}
                  bodyClassName="px-2 sm:px-3"
                >
                  {data.songs.length === 0 ? (
                    <EmptyState title="Keine Songs" />
                  ) : (
                    <SongList songs={data.songs} />
                  )}
                </Panel>
                <div className="grid gap-6">
                  <Panel
                    title="Am häufigsten übersprungen"
                    description="Höchste Skip-Quote in dieser Quelle, ab 2 gemessenen Wiedergaben"
                    bodyClassName="px-2 sm:px-3"
                  >
                    {data.mostSkipped.length === 0 ? (
                      <EmptyState title="Nichts übersprungen">
                        Der Skip-Tracker hat in dieser Quelle keinen Song
                        mehrfach gemessen und übersprungen.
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
  const s = data.source;
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatTile
        label="Plays"
        value={formatNumber(s.count)}
        secondary={`${formatRatio(s.share, 1)} aller Plays mit Quelle`}
      />
      <StatTile label="Hörzeit" value={formatDuration(s.durationMs)} />
      <StatTile
        label="Verschiedene Songs"
        value={formatNumber(data.tracks)}
        secondary={
          data.lastPlayedAt
            ? `zuletzt ${relativeTime(new Date(data.lastPlayedAt))}`
            : undefined
        }
      />
      <StatTile
        label="Skip-Quote"
        value={s.events > 0 ? formatRatio(s.skips / s.events, 0) : "–"}
        secondary={
          s.events > 0
            ? `${formatNumber(s.skips)} von ${formatNumber(s.events)} übersprungen`
            : "noch nicht gemessen"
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
            ? `Woche ab ${label(p.date, true)}`
            : label(p.date, true)
        }
        rows={[
          {
            color: colors.series[0],
            value: formatNumber(p.plays),
            label: "Plays",
          },
        ]}
      />
    );
  };
  return (
    <ChartCard
      title="Verlauf"
      description="Plays aus dieser Quelle je Zeitabschnitt"
      height={260}
      empty={
        rows.length === 0 ? (
          <EmptyState title="Kein Verlauf in diesem Zeitraum" />
        ) : undefined
      }
      table={{
        columns: ["Zeitraum", "Plays"],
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
            name="Plays"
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
  const colors = useChartColors();
  const ax = axisProps(colors);
  const rows = hours.map((plays, hour) => ({ hour, plays }));
  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as (typeof rows)[number] | undefined;
    if (!active || !p) return null;
    return (
      <TooltipBox
        title={`${p.hour}:00 – ${p.hour}:59 Uhr`}
        rows={[
          {
            color: colors.series[0],
            value: formatNumber(p.plays),
            label: "Plays",
          },
        ]}
      />
    );
  };
  return (
    <ChartCard
      title="Tageszeit"
      description="Wann du aus dieser Quelle hörst (Plays je Stunde)"
      height={260}
      empty={
        hours.every((h) => h === 0) ? (
          <EmptyState title="Keine Plays" />
        ) : undefined
      }
      table={{
        columns: ["Stunde", "Plays"],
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
            name="Plays"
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
                    {s.skips} von {s.events} übersprungen
                  </span>
                </>
              ) : (
                <>
                  <span className="tabular block text-sm font-medium">
                    {formatNumber(s.plays)} {s.plays === 1 ? "Play" : "Plays"}
                  </span>
                  <span className="tabular text-muted-foreground block text-xs">
                    {skips ??
                      (s.lastPlayedAt
                        ? `zuletzt ${relativeTime(new Date(s.lastPlayedAt))}`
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
  return (
    <Panel
      title="Künstler"
      description="Am meisten gehört aus dieser Quelle"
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
              {formatNumber(a.plays)} Plays
            </span>
          </li>
        ))}
      </ol>
    </Panel>
  );
}
