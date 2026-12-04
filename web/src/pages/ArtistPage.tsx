import { useState } from "react";
import { useParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { toast } from "sonner";
import { Ban, ListMusic, Mic2, MoreHorizontal, Undo2 } from "lucide-react";
import { api, isNeverListened } from "@/api/endpoints";
import type { ArtistStats } from "@/api/types";
import { ChartCard, TooltipBox } from "@/components/charts/chart-kit";
import { HourBarChart } from "@/components/charts/HourBarChart";
import { Cover, PlayCover } from "@/components/Cover";
import { BestPeriodCard } from "@/components/entity/BestPeriodCard";
import { EntityHeader } from "@/components/entity/EntityHeader";
import { FirstLastCard } from "@/components/entity/FirstLastCard";
import { RankWidget } from "@/components/entity/RankWidget";
import { AlbumLink, TrackLink } from "@/components/Links";
import { Panel } from "@/components/Panel";
import {
  EmptyState,
  ErrorState,
  Spinner,
  errorText,
} from "@/components/States";
import { TrackOptions } from "@/components/TrackSelection";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useApp } from "@/context/app-context";
import { usePlaylist } from "@/context/playlist-context";
import { useArtists } from "@/hooks/use-entities";
import { DateFormatter } from "@/lib/date";
import { formatNumber, formatPercent } from "@/lib/format";
import { msToMinutes } from "@/lib/stats";

interface HourDatum {
  hour: number;
  value: number;
  count: number;
  duration: number;
}

function dayData(rows: ArtistStats["dayRepartition"]): {
  data: HourDatum[];
  total: number;
  totalDuration: number;
} {
  const total = rows.reduce((a, r) => a + r.count, 0);
  const totalDuration = rows.reduce((a, r) => a + r.duration, 0);
  const data = Array.from({ length: 24 }, (_, hour) => {
    const r = rows.find((x) => x._id === hour);
    const count = r?.count ?? 0;
    return {
      hour,
      count,
      duration: r?.duration ?? 0,
      value: total > 0 ? Math.floor((count / total) * 1000) / 10 : 0,
    };
  });
  return { data, total, totalDuration };
}

function BlacklistAction({
  artistId,
  artistName,
}: {
  artistId: string;
  artistName: string;
}) {
  const { user, refreshUser } = useApp();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const blacklisted =
    user?.settings.blacklistedArtists?.includes(artistId) ?? false;

  const confirm = async () => {
    setBusy(true);
    try {
      if (blacklisted) await api.unblacklistArtist(artistId);
      else await api.blacklistArtist(artistId);
      await refreshUser();
      toast.success(
        blacklisted
          ? `${artistName} wird wieder gezählt.`
          : `${artistName} wird ab jetzt ausgeblendet.`,
      );
      setOpen(false);
    } catch (err) {
      toast.error(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="outline"
            size="icon"
            aria-label={`Optionen für ${artistName}`}
          >
            <MoreHorizontal className="size-4" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {blacklisted ? (
            <DropdownMenuItem onSelect={() => setOpen(true)}>
              <Undo2 aria-hidden /> Wieder in Statistiken zählen
            </DropdownMenuItem>
          ) : (
            <DropdownMenuItem
              variant="destructive"
              onSelect={() => setOpen(true)}
            >
              <Ban aria-hidden /> Aus Statistiken ausblenden
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      <Dialog open={open} onOpenChange={(o) => !busy && setOpen(o)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {blacklisted
                ? `${artistName} wieder zählen?`
                : `${artistName} ausblenden?`}
            </DialogTitle>
            <DialogDescription>
              {blacklisted
                ? "Der Artist erscheint wieder in allen Statistiken und Ranglisten."
                : "Der Artist wird aus allen Statistiken und Ranglisten entfernt. Die Hördaten bleiben gespeichert, du kannst das jederzeit hier oder in den Einstellungen rückgängig machen."}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setOpen(false)}
              disabled={busy}
            >
              Abbrechen
            </Button>
            <Button
              variant={blacklisted ? "default" : "destructive"}
              onClick={() => void confirm()}
              disabled={busy}
            >
              {blacklisted ? "Wieder zählen" : "Ausblenden"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

export default function ArtistPage() {
  const { id = "" } = useParams();
  const { guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const stats = useQuery({
    queryKey: ["artist-stats", id],
    queryFn: () => api.artistStats(id),
    enabled: Boolean(id),
  });
  const rank = useQuery({
    queryKey: ["artist-rank", id],
    queryFn: () => api.artistRank(id),
    enabled: Boolean(id),
  });
  const { artists: neighbours } = useArtists(
    rank.data?.results.map((r) => r.id) ?? [],
  );

  if (stats.isLoading) return <Spinner className="py-16" />;
  if (stats.error)
    return (
      <ErrorState error={stats.error} retry={() => void stats.refetch()} />
    );
  if (!stats.data || isNeverListened(stats.data)) {
    return <NeverListenedArtist id={id} />;
  }
  const s = stats.data;
  const { data: hours, total, totalDuration } = dayData(s.dayRepartition);
  const genres = s.artist.genres?.join(", ");

  return (
    <>
      <EntityHeader
        kind="Artist"
        name={s.artist.name}
        media={
          <Cover images={s.artist.images} size={160} kind="artist" alt="" />
        }
        meta={genres ? <span>{genres}</span> : undefined}
        actions={
          !guest ? (
            <BlacklistAction
              artistId={s.artist.id}
              artistName={s.artist.name}
            />
          ) : undefined
        }
      />

      <div className="grid gap-5 lg:grid-cols-3">
        <RankWidget
          description="Unter allen Artists, die du gehört hast"
          currentId={s.artist.id}
          rank={rank.data}
          loading={rank.isLoading}
          error={rank.error}
          retry={() => void rank.refetch()}
          resolve={(aid) => {
            const a =
              neighbours[aid] ?? (aid === s.artist.id ? s.artist : undefined);
            return a
              ? {
                  name: a.name,
                  href: `/artist/${a.id}`,
                  cover: <Cover images={a.images} size={28} kind="artist" />,
                }
              : undefined;
          }}
        />
        <Panel title="Songs gehört">
          <p className="display tabular text-5xl font-bold">
            {formatNumber(s.total.count)}
          </p>
          <p className="text-muted-foreground mt-1 text-sm">
            {s.total.count === 1 ? "Wiedergabe" : "Wiedergaben"} insgesamt, seit
            dem ersten Mal
          </p>
        </Panel>
        <BestPeriodCard periods={s.bestPeriod} />
      </div>

      <div className="mt-5 grid gap-5 lg:grid-cols-2">
        <FirstLastCard
          first={{
            playedAt: s.firstLast.first.played_at,
            track: s.firstLast.first.track,
            images: s.firstLast.first.track.album.images,
          }}
          last={{
            playedAt: s.firstLast.last.played_at,
            track: s.firstLast.last.track,
            images: s.firstLast.last.track.album.images,
          }}
        />
        <ChartCard
          title="Tagesverteilung"
          description="Zu welcher Uhrzeit du diesen Artist hörst"
          height={220}
          empty={
            total === 0 ? (
              <p className="text-muted-foreground text-sm">Keine Daten.</p>
            ) : undefined
          }
          table={{
            columns: ["Uhrzeit", "Anteil", "Songs", "Minuten"],
            rows: hours.map((h) => [
              DateFormatter.hourOfDay(h.hour),
              formatPercent(h.value, 1),
              formatNumber(h.count),
              formatNumber(msToMinutes(h.duration)),
            ]),
          }}
        >
          <HourBarChart
            data={hours}
            renderTooltip={(d, color) => (
              <TooltipBox
                title={`${DateFormatter.hourOfDay(d.hour)} bis ${DateFormatter.hourOfDay((d.hour + 1) % 24)}`}
                rows={[
                  {
                    color,
                    value: formatPercent(d.value, 1),
                    label: "aller Wiedergaben",
                  },
                  {
                    value: `${formatNumber(d.count)} von ${formatNumber(total)}`,
                    label: "Songs",
                  },
                  {
                    value: `${formatNumber(msToMinutes(d.duration))} von ${formatNumber(msToMinutes(totalDuration))}`,
                    label: "Minuten",
                  },
                ]}
              />
            )}
          />
        </ChartCard>
      </div>

      <div className="mt-5 grid gap-5 lg:grid-cols-2">
        <Panel
          title="Meistgehörte Songs"
          actions={
            !guest ? (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="size-8"
                    aria-label="Optionen für die meistgehörten Songs"
                  >
                    <MoreHorizontal className="size-4" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem
                    onSelect={() =>
                      openPlaylist(
                        { type: "top-artist", nb: 10, artistId: s.artist.id },
                        { suggestedName: `Top 10 ${s.artist.name}` },
                      )
                    }
                  >
                    <ListMusic aria-hidden /> Playlist erstellen
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            ) : undefined
          }
        >
          <ol className="grid gap-0.5">
            {s.mostListened.slice(0, 10).map((m, i) => (
              <li
                key={m.track.id}
                className="group/row hover:bg-accent/60 grid grid-cols-[1.5rem_40px_minmax(0,1fr)_auto_2rem] items-center gap-3 rounded-lg px-2 py-1"
              >
                <span className="tabular text-muted-foreground text-right text-sm">
                  {i + 1}
                </span>
                <PlayCover
                  trackId={m.track.id}
                  trackName={m.track.name}
                  images={m.track.album.images}
                  size={40}
                />
                <TrackLink
                  track={m.track}
                  className="truncate text-sm font-medium"
                />
                <span className="tabular text-muted-foreground text-sm">
                  {formatNumber(m.count)}-mal
                </span>
                <TrackOptions track={m.track} artistId={s.artist.id} />
              </li>
            ))}
          </ol>
        </Panel>
        <Panel title="Meistgehörte Alben">
          <ol className="grid gap-0.5">
            {s.albumMostListened.slice(0, 10).map((m, i) => (
              <li
                key={m.album.id}
                className="hover:bg-accent/60 grid grid-cols-[1.5rem_40px_minmax(0,1fr)_auto] items-center gap-3 rounded-lg px-2 py-1"
              >
                <span className="tabular text-muted-foreground text-right text-sm">
                  {i + 1}
                </span>
                <Cover images={m.album.images} size={40} />
                <AlbumLink
                  album={m.album}
                  className="truncate text-sm font-medium"
                />
                <span className="tabular text-muted-foreground text-sm">
                  {formatNumber(m.count)}-mal
                </span>
              </li>
            ))}
          </ol>
        </Panel>
      </div>
    </>
  );
}

/**
 * Artist without plays (e.g. linked from the Spotify top lists): header with
 * image and name, so it is clear which artist it is.
 */
function NeverListenedArtist({ id }: { id: string }) {
  const { artists, loaded } = useArtists([id]);
  const artist = artists[id];

  if (!loaded) return <Spinner className="py-16" />;
  return (
    <>
      {artist && (
        <EntityHeader
          kind="Artist"
          name={artist.name}
          media={
            <Cover images={artist.images} size={160} kind="artist" alt="" />
          }
        />
      )}
      <Panel className={artist ? undefined : "mt-6"}>
        <EmptyState
          icon={<Mic2 className="size-6" />}
          title="Diesen Artist hast du noch nie gehört"
        >
          Sobald du einen Song dieses Artists hörst, erscheinen hier seine
          Statistiken.
        </EmptyState>
      </Panel>
    </>
  );
}
