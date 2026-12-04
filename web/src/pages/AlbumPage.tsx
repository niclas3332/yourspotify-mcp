import { useParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { Disc3 } from "lucide-react";
import { api, isNeverListened } from "@/api/endpoints";
import { Cover, PlayCover } from "@/components/Cover";
import { EntityHeader } from "@/components/entity/EntityHeader";
import { FirstLastCard } from "@/components/entity/FirstLastCard";
import { RankWidget } from "@/components/entity/RankWidget";
import { ArtistLink, ArtistLinks, TrackLink } from "@/components/Links";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { TrackOptions } from "@/components/TrackSelection";
import { useAlbums } from "@/hooks/use-entities";
import { formatDuration, formatNumber } from "@/lib/format";

export default function AlbumPage() {
  const { id = "" } = useParams();
  const stats = useQuery({
    queryKey: ["album-stats", id],
    queryFn: () => api.albumStats(id),
    enabled: Boolean(id),
  });
  const rank = useQuery({
    queryKey: ["album-rank", id],
    queryFn: () => api.albumRank(id),
    enabled: Boolean(id),
  });
  const { albums: neighbours } = useAlbums(
    rank.data?.results.map((r) => r.id) ?? [],
  );

  if (stats.isLoading) return <Spinner className="py-16" />;
  if (stats.error)
    return (
      <ErrorState error={stats.error} retry={() => void stats.refetch()} />
    );
  if (!stats.data || isNeverListened(stats.data)) {
    return (
      <Panel className="mt-6">
        <EmptyState
          icon={<Disc3 className="size-6" />}
          title="Dieses Album hast du noch nie gehört"
        >
          Sobald du einen Song dieses Albums hörst, erscheinen hier seine
          Statistiken.
        </EmptyState>
      </Panel>
    );
  }

  const s = stats.data;
  const totalDuration = s.tracks.reduce(
    (a, t) => a + (t.track.duration_ms ?? 0),
    0,
  );
  const totalCount = s.tracks.reduce((a, t) => a + t.count, 0);
  const sorted = [...s.tracks].sort((a, b) => b.count - a.count);
  const primaryArtist = s.artists[0];

  return (
    <>
      <EntityHeader
        kind="Album"
        name={s.album.name}
        media={<Cover images={s.album.images} size={160} alt="" />}
        meta={
          s.artists.length > 0 ? <ArtistLinks artists={s.artists} /> : undefined
        }
      />

      <div className="grid gap-5 lg:grid-cols-3">
        <RankWidget
          description="Unter allen Alben, die du gehört hast"
          currentId={s.album.id}
          rank={rank.data}
          loading={rank.isLoading}
          error={rank.error}
          retry={() => void rank.refetch()}
          resolve={(aid) => {
            const a =
              neighbours[aid] ?? (aid === s.album.id ? s.album : undefined);
            return a
              ? {
                  name: a.name,
                  href: `/album/${a.id}`,
                  cover: <Cover images={a.images} size={28} />,
                }
              : undefined;
          }}
        />
        <Panel title="Kontext">
          <ul className="grid gap-2">
            {s.artists.map((a) => (
              <li key={a.id} className="flex items-center gap-3">
                <Cover images={a.images} size={36} kind="artist" />
                <ArtistLink artist={a} className="truncate font-medium" />
              </li>
            ))}
          </ul>
          <dl className="mt-4 grid grid-cols-2 gap-3 text-sm">
            <div>
              <dt className="text-muted-foreground">Songs gehört</dt>
              <dd className="tabular font-medium">
                {formatNumber(s.tracks.length)}
              </dd>
            </div>
            <div>
              <dt className="text-muted-foreground">Länge dieser Songs</dt>
              <dd className="tabular font-medium">
                {formatDuration(totalDuration)}
              </dd>
            </div>
            <div>
              <dt className="text-muted-foreground">Wiedergaben</dt>
              <dd className="tabular font-medium">
                {formatNumber(totalCount)}
              </dd>
            </div>
          </dl>
        </Panel>
        <FirstLastCard
          first={{
            playedAt: s.firstLast.first.played_at,
            track: s.firstLast.first.track,
            images: s.album.images,
          }}
          last={{
            playedAt: s.firstLast.last.played_at,
            track: s.firstLast.last.track,
            images: s.album.images,
          }}
        />
      </div>

      <Panel title="Meistgehörte Songs" className="mt-5">
        {sorted.length === 0 ? (
          <p className="text-muted-foreground text-sm">Keine Songs.</p>
        ) : (
          <ol className="grid gap-0.5">
            {sorted.map((t, i) => (
              <li
                key={t.track.id}
                className="group/row hover:bg-accent/60 grid grid-cols-[1.5rem_40px_minmax(0,1fr)_auto_2rem] items-center gap-3 rounded-lg px-2 py-1"
              >
                <span className="tabular text-muted-foreground text-right text-sm">
                  {i + 1}
                </span>
                <PlayCover
                  trackId={t.track.id}
                  trackName={t.track.name}
                  images={s.album.images}
                  size={40}
                />
                <TrackLink
                  track={t.track}
                  className="truncate text-sm font-medium"
                />
                <span className="tabular text-muted-foreground text-sm">
                  {formatNumber(t.count)}-mal
                </span>
                <TrackOptions
                  track={t.track}
                  artistId={t.track.artists[0] ?? primaryArtist?.id}
                />
              </li>
            ))}
          </ol>
        )}
      </Panel>
    </>
  );
}
