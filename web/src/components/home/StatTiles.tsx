import { api } from "@/api/endpoints";
import { StatTile } from "@/components/StatTile";
import { ErrorState } from "@/components/States";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { intervalToDisplay } from "@/lib/date";
import { formatDuration, formatMinutes, formatNumber } from "@/lib/format";
import { getLastPeriod, type Interval } from "@/lib/intervals";
import { getPercentMore } from "@/lib/stats";

const DELTA_HINT = "als im gleich langen Zeitraum davor";

/** Same query for the interval and the same-length period before it. */
function useCompare<T>(
  key: string,
  fetch: (start: Date, end: Date) => Promise<T>,
) {
  const now = useIntervalQuery([key, "all"], (i: Interval) =>
    fetch(i.start, i.end),
  );
  const prev = useIntervalQuery([key, "all", "previous"], (i: Interval) => {
    const p = getLastPeriod(i.start, i.end);
    return fetch(p.start, p.end);
  });
  const p = getLastPeriod(now.interval.start, now.interval.end);
  return {
    now: now.data,
    prev: prev.data,
    loading: now.isLoading || prev.isLoading,
    error: now.error ?? prev.error,
    retry: () => {
      now.refetch();
      prev.refetch();
    },
    hint: `${DELTA_HINT} (${intervalToDisplay(p.start, p.end)})`,
  };
}

export function SongsListenedTile() {
  const q = useCompare("songs-per", (s, e) => api.songsPer(s, e, "all"));
  if (q.error)
    return <TileError label="Songs gehört" error={q.error} retry={q.retry} />;
  const count = q.now?.[0]?.count ?? 0;
  const differents = q.now?.[0]?.differents ?? 0;
  const old = q.prev?.[0]?.count ?? 0;
  return (
    <StatTile
      label="Songs gehört"
      loading={q.loading}
      value={formatNumber(count)}
      secondary={`${formatNumber(differents)} verschiedene`}
      delta={getPercentMore(old, count)}
      deltaHint={q.hint}
    />
  );
}

export function TimeListenedTile() {
  const q = useCompare("time-per", (s, e) => api.timePer(s, e, "all"));
  if (q.error)
    return <TileError label="Zeit gehört" error={q.error} retry={q.retry} />;
  const ms = q.now?.[0]?.count ?? 0;
  const old = q.prev?.[0]?.count ?? 0;
  return (
    <StatTile
      label="Zeit gehört"
      loading={q.loading}
      value={formatMinutes(ms)}
      unit="Min."
      secondary={ms >= 3_600_000 ? `(${formatDuration(ms)})` : undefined}
      delta={getPercentMore(old, ms)}
      deltaHint={q.hint}
    />
  );
}

export function ArtistsListenedTile() {
  const q = useCompare("different-artists-per", (s, e) =>
    api.differentArtistsPer(s, e, "all"),
  );
  if (q.error)
    return <TileError label="Artists gehört" error={q.error} retry={q.retry} />;
  const count = q.now?.[0]?.differents ?? 0;
  const old = q.prev?.[0]?.differents ?? 0;
  return (
    <StatTile
      label="Artists gehört"
      loading={q.loading}
      value={formatNumber(count)}
      secondary="verschiedene"
      delta={getPercentMore(old, count)}
      deltaHint={q.hint}
    />
  );
}

function TileError({
  label,
  error,
  retry,
}: {
  label: string;
  error: unknown;
  retry: () => void;
}) {
  return (
    <section className="bg-card flex flex-col gap-2 rounded-xl border px-5 py-4">
      <h2 className="text-muted-foreground text-sm font-medium">{label}</h2>
      <ErrorState error={error} retry={retry} />
    </section>
  );
}
