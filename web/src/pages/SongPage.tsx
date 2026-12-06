import { useParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { Music2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, isNeverListened } from "@/api/endpoints";
import { Cover, PlayCover } from "@/components/Cover";
import { BestPeriodCard } from "@/components/entity/BestPeriodCard";
import { EntityHeader } from "@/components/entity/EntityHeader";
import { FirstLastCard } from "@/components/entity/FirstLastCard";
import { RankWidget } from "@/components/entity/RankWidget";
import { TrackLocalCard } from "@/components/entity/TrackLocalCard";
import { TrackSourcesCard } from "@/components/entity/TrackSourcesCard";
import { AlbumLink, ArtistLink, ArtistLinks } from "@/components/Links";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { useApp } from "@/context/app-context";
import { DateFormatter, relativeTime } from "@/lib/date";
import { formatNumber, formatTrackLength } from "@/lib/format";

export default function SongPage() {
  const { t } = useTranslation("entity");
  const { id = "" } = useParams();
  const { guest } = useApp();
  const stats = useQuery({
    queryKey: ["track-stats", id],
    queryFn: () => api.trackStats(id),
    enabled: Boolean(id),
  });
  const rank = useQuery({
    queryKey: ["track-rank", id],
    queryFn: () => api.trackRank(id),
    enabled: Boolean(id),
  });
  const neighbourIds = [
    ...new Set(rank.data?.results.map((r) => r.id) ?? []),
  ].sort();
  const neighbours = useQuery({
    queryKey: ["tracks", neighbourIds],
    queryFn: () => api.tracks(neighbourIds),
    enabled: neighbourIds.length > 0,
    staleTime: 10 * 60_000,
  });

  if (stats.isLoading) return <Spinner className="py-16" />;
  if (stats.error)
    return (
      <ErrorState error={stats.error} retry={() => void stats.refetch()} />
    );
  if (!stats.data || isNeverListened(stats.data)) {
    return <NeverListenedSong id={id} guest={guest} />;
  }

  const s = stats.data;
  const first = s.firstLast.first;
  const last = s.firstLast.last;

  return (
    <>
      <EntityHeader
        kind={t("common:entities.song", { count: 1 })}
        name={s.track.name}
        media={
          guest ? (
            <Cover images={s.album.images} size={160} alt="" />
          ) : (
            <PlayCover
              trackId={s.track.id}
              trackName={s.track.name}
              images={s.album.images}
              size={160}
            />
          )
        }
        meta={
          <>
            <ArtistLink
              artist={s.artist}
              className="text-foreground font-medium"
            />
            <span className="tabular">
              , {formatTrackLength(s.track.duration_ms)}
            </span>
          </>
        }
      />

      <div className="grid gap-5 lg:grid-cols-3">
        <RankWidget
          description={t("songPage.rankDescription")}
          currentId={s.track.id}
          rank={rank.data}
          loading={rank.isLoading}
          error={rank.error}
          retry={() => void rank.refetch()}
          resolve={(tid) => {
            const t =
              neighbours.data?.find((x) => x.id === tid) ??
              (tid === s.track.id ? s.track : undefined);
            return t ? { name: t.name, href: `/song/${t.id}` } : undefined;
          }}
        />
        <Panel title={t("context")}>
          <dl className="grid gap-3">
            <div className="flex items-center gap-3">
              <Cover images={s.artist.images} size={40} kind="artist" />
              <div className="min-w-0">
                <dt className="text-muted-foreground text-xs">
                  {t("common:entities.artist", { count: 1 })}
                </dt>
                <dd className="truncate font-medium">
                  <ArtistLink artist={s.artist} />
                </dd>
              </div>
            </div>
            <div className="flex items-center gap-3">
              <Cover images={s.album.images} size={40} />
              <div className="min-w-0">
                <dt className="text-muted-foreground text-xs">
                  {t("common:entities.album", { count: 1 })}
                </dt>
                <dd className="truncate font-medium">
                  <AlbumLink album={s.album} />
                </dd>
              </div>
            </div>
          </dl>
        </Panel>
        <Panel title={t("songPage.playCount")}>
          <p className="display tabular text-5xl font-bold">
            {formatNumber(s.total.count)}
          </p>
          <p className="text-muted-foreground mt-1 text-sm">
            {t("songPage.total", { count: s.total.count })}
          </p>
        </Panel>
      </div>

      <div className="mt-5 grid gap-5 lg:grid-cols-3">
        <FirstLastCard
          showTrack={false}
          first={{ playedAt: first.played_at, track: s.track }}
          last={{ playedAt: last.played_at, track: s.track }}
        />
        <BestPeriodCard periods={s.bestPeriod} />
        <Panel title={t("songPage.recentlyPlayed")}>
          {s.recentHistory.length === 0 ? (
            <p className="text-muted-foreground text-sm">
              {t("songPage.noEntries")}
            </p>
          ) : (
            <ol className="grid gap-1.5">
              {s.recentHistory.map((h, i) => {
                const date = new Date(h.played_at);
                return (
                  <li
                    key={h._id ?? `${h.played_at}-${i}`}
                    className="flex items-baseline justify-between gap-3 text-sm"
                  >
                    <time
                      dateTime={date.toISOString()}
                      className="tabular font-medium"
                    >
                      {DateFormatter.dateTime(date)}
                    </time>
                    <span className="text-muted-foreground truncate text-xs">
                      {relativeTime(date)}
                    </span>
                  </li>
                );
              })}
            </ol>
          )}
        </Panel>
      </div>

      <TrackSourcesCard trackId={s.track.id} />
      {!guest && <TrackLocalCard trackId={s.track.id} />}
    </>
  );
}

/**
 * Song without plays (e.g. linked from the cleanup or a backup): header with
 * cover, artists and album, so it is clear which song it is.
 */
function NeverListenedSong({ id, guest }: { id: string; guest: boolean }) {
  const { t: tr } = useTranslation("entity");
  const track = useQuery({
    queryKey: ["tracks", [id]],
    queryFn: () => api.tracks([id]),
  });
  const t = track.data?.[0];
  const album = useQuery({
    queryKey: ["albums", [t?.album]],
    queryFn: () => api.albums([t!.album]),
    enabled: Boolean(t?.album),
  });
  const artists = useQuery({
    queryKey: ["artists", t?.artists],
    queryFn: () => api.artists(t!.artists),
    enabled: Boolean(t?.artists.length),
  });
  const al = album.data?.[0];

  if (track.isLoading) return <Spinner className="py-16" />;
  return (
    <>
      {t && (
        <EntityHeader
          kind={tr("common:entities.song", { count: 1 })}
          name={t.name}
          media={
            guest ? (
              <Cover images={al?.images} size={160} alt="" />
            ) : (
              <PlayCover
                trackId={t.id}
                trackName={t.name}
                images={al?.images}
                size={160}
              />
            )
          }
          meta={
            <>
              {artists.data && artists.data.length > 0 && (
                <ArtistLinks
                  artists={artists.data}
                  className="text-foreground font-medium"
                />
              )}
              {al && (
                <>
                  {" · "}
                  <AlbumLink album={al} />
                </>
              )}
              <span className="tabular">
                {" · "}
                {formatTrackLength(t.duration_ms)}
              </span>
            </>
          }
        />
      )}
      <Panel className={t ? undefined : "mt-6"}>
        <EmptyState
          icon={<Music2 className="size-6" />}
          title={tr("songPage.neverListenedTitle")}
        >
          {tr("songPage.neverListened")}
        </EmptyState>
      </Panel>
      {!guest && t && <TrackLocalCard trackId={t.id} />}
    </>
  );
}
