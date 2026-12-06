import { useState } from "react";
import { Link, useParams, useSearchParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, HeartHandshake, ListMusic } from "lucide-react";
import { Trans, useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import type { Album, Artist, CollaborativeMode, Track } from "@/api/types";
import { Cover, PlayCover } from "@/components/Cover";
import { AlbumLink, ArtistLink, TrackLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { TrackOptions } from "@/components/TrackSelection";
import {
  Cell,
  ColumnHeader,
  RankCell,
  TopHeader,
} from "@/components/tops/TopCells";
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { usePlaylist } from "@/context/playlist-context";
import { intervalToDisplay } from "@/lib/date";
import {
  intervalKey,
  queryToDetail,
  resolveInterval,
  type IntervalDetail,
} from "@/lib/intervals";
import { cn } from "@/lib/utils";

type AffinityType = "songs" | "albums" | "artists";

interface Row {
  key: string;
  track?: Track;
  album?: Album;
  artist?: Artist;
  scores: Record<string, unknown>;
}

const WEEK: IntervalDetail = { type: "preset", name: "week" };

const GRID: Record<AffinityType, string> = {
  songs:
    "grid-cols-[2rem_44px_minmax(0,1fr)_2rem] md:grid-cols-[2.5rem_44px_minmax(0,1fr)_minmax(0,14rem)_2rem] lg:grid-cols-[2.5rem_44px_minmax(0,1.3fr)_minmax(0,1fr)_minmax(0,14rem)_2rem]",
  albums:
    "grid-cols-[2rem_44px_minmax(0,1fr)] md:grid-cols-[2.5rem_44px_minmax(0,1fr)_minmax(0,14rem)]",
  artists:
    "grid-cols-[2rem_44px_minmax(0,1fr)] md:grid-cols-[2.5rem_44px_minmax(0,1fr)_minmax(0,14rem)]",
};

function isType(v: string | undefined): v is AffinityType {
  return v === "songs" || v === "albums" || v === "artists";
}

function isMode(v: string | undefined): v is CollaborativeMode {
  return v === "minima" || v === "average";
}

export default function AffinityResult() {
  const { t } = useTranslation("affinity");
  const params = useParams();
  const [search] = useSearchParams();
  const { user, accounts, guest } = useApp();
  const { openPlaylist } = usePlaylist();
  // "now" is fixed once, so the query key stays stable.
  const [now] = useState(() => new Date());

  const type = params.type;
  const mode = params.mode;
  const ids = (search.get("ids") ?? "").split(",").filter(Boolean);
  const detail = queryToDetail(search, "c") ?? WEEK;
  const me = user?._id ?? "";
  const realIds = [me, ...ids.filter((id) => id !== me)];

  // "Gesamt": from the oldest first listen of all compared people.
  const firstListens = accounts
    .filter((a) => realIds.includes(a.id))
    .map((a) => a.firstListenedAt)
    .filter((d): d is string => Boolean(d))
    .sort();
  const oldest = firstListens[0] ?? user?.firstListenedAt ?? null;
  const interval = resolveInterval(detail, oldest, now);
  const waitForAccounts = detail.type === "userbased" && accounts.length === 0;

  const valid = isType(type) && isMode(mode) && ids.length > 0;
  const q = useQuery({
    queryKey: [
      "collaborative",
      type,
      mode,
      [...ids].sort(),
      intervalKey(interval),
    ],
    enabled: valid && !waitForAccounts,
    queryFn: async (): Promise<Row[]> => {
      if (!isType(type) || !isMode(mode)) return [];
      if (type === "songs") {
        const res = await api.collaborativeSongs(
          ids,
          interval.start,
          interval.end,
          mode,
        );
        return res.map((r) => ({
          key: r.track.id,
          track: r.track,
          album: r.album,
          artist: r.artist,
          scores: r,
        }));
      }
      if (type === "albums") {
        const res = await api.collaborativeAlbums(
          ids,
          interval.start,
          interval.end,
          mode,
        );
        return res.map((r) => ({
          key: r.album.id,
          album: r.album,
          artist: r.artist,
          scores: r,
        }));
      }
      const res = await api.collaborativeArtists(
        ids,
        interval.start,
        interval.end,
        mode,
      );
      return res.map((r) => ({
        key: r.artist.id,
        artist: r.artist,
        scores: r,
      }));
    },
  });

  const usernameOf = (id: string) =>
    id === me
      ? (user?.username ?? t("result.you"))
      : (accounts.find((a) => a.id === id)?.username ??
        t("result.unknownUser"));

  const favouriteOf = (scores: Record<string, unknown>) => {
    let best: string | null = null;
    let bestValue = -Infinity;
    for (const id of realIds) {
      const v = scores[id];
      if (typeof v === "number" && v > bestValue) {
        bestValue = v;
        best = id;
      }
    }
    return best;
  };

  const back = (
    <Button asChild variant="ghost" size="sm" className="-ml-2 mb-2">
      <Link to="/collaborative/affinity">
        <ArrowLeft className="mr-1.5 size-4" aria-hidden />
        {t("back")}
      </Link>
    </Button>
  );

  if (!valid) {
    return (
      <>
        {back}
        <PageHeader title={t("title")} showInterval={false} />
        <Panel>
          <EmptyState
            icon={<HeartHandshake className="size-6" />}
            title={t("invalid.title")}
          >
            {t("invalid.text")}
          </EmptyState>
        </Panel>
      </>
    );
  }

  const createPlaylist = () =>
    openPlaylist(
      {
        type: "affinity",
        userIds: realIds,
        mode,
        interval: {
          start: interval.start.getTime(),
          end: interval.end.getTime(),
        },
        nb: 50,
      },
      {
        suggestedName: t("result.playlistName", {
          names: realIds.map(usernameOf).join(", "),
        }),
      },
    );

  const rows = q.data ?? [];
  const grid = GRID[type];

  return (
    <>
      {back}
      <PageHeader
        title={t(`result.title.${type}`)}
        showInterval={false}
        subtitle={
          <Trans
            t={t}
            i18nKey="result.subtitle"
            values={{
              names: realIds.map(usernameOf).join(", "),
              mode: t(`modes.${mode}.label`),
              interval: intervalToDisplay(interval.start, interval.end),
            }}
            components={{ period: <span className="tabular" /> }}
          />
        }
      />
      <Panel
        title={t("result.ranking")}
        bodyClassName="px-2 sm:px-3"
        actions={
          type === "songs" && !guest && rows.length > 0 ? (
            <Button size="sm" variant="outline" onClick={createPlaylist}>
              <ListMusic className="mr-1.5 size-4" aria-hidden />
              {t("createPlaylist")}
            </Button>
          ) : undefined
        }
      >
        {q.isLoading || waitForAccounts ? (
          <Spinner className="px-3 py-8" label={t("calculating")} />
        ) : q.error ? (
          <div className="px-3">
            <ErrorState error={q.error} retry={() => void q.refetch()} />
          </div>
        ) : rows.length === 0 ? (
          <EmptyState
            className="px-3"
            icon={<HeartHandshake className="size-6" />}
            title={t("result.emptyTitle")}
          >
            {t("result.empty")}
          </EmptyState>
        ) : (
          <div role="grid" aria-readonly aria-label={t(`result.title.${type}`)}>
            <TopHeader className={grid}>
              <ColumnHeader className="text-right">#</ColumnHeader>
              <ColumnHeader>
                <span className="sr-only">
                  {type === "artists"
                    ? t("result.columns.image")
                    : t("result.columns.cover")}
                </span>
              </ColumnHeader>
              <ColumnHeader>
                {type === "songs"
                  ? t("result.columns.title")
                  : type === "albums"
                    ? t("result.columns.album")
                    : t("result.columns.artist")}
              </ColumnHeader>
              {type === "songs" && (
                <ColumnHeader className="hidden lg:block">
                  {t("result.columns.album")}
                </ColumnHeader>
              )}
              <ColumnHeader className="hidden md:block">
                {t("result.likedMostBy")}
              </ColumnHeader>
              {type === "songs" && (
                <ColumnHeader>
                  <span className="sr-only">{t("result.columns.options")}</span>
                </ColumnHeader>
              )}
            </TopHeader>
            <div role="rowgroup">
              {rows.map((r, index) => {
                const fav = favouriteOf(r.scores);
                return (
                  <div
                    key={r.key}
                    role="row"
                    className={cn(
                      "group/row hover:bg-accent/60 grid items-center gap-3 rounded-lg px-2 py-1.5 transition-colors",
                      grid,
                    )}
                  >
                    <RankCell rank={index + 1} />
                    <Cell>
                      {r.track ? (
                        <PlayCover
                          trackId={r.track.id}
                          trackName={r.track.name}
                          images={r.album?.images}
                          size={44}
                        />
                      ) : r.album ? (
                        <Cover images={r.album.images} size={44} />
                      ) : (
                        <Cover
                          images={r.artist?.images}
                          size={44}
                          kind="artist"
                        />
                      )}
                    </Cell>
                    <Cell>
                      {r.track ? (
                        <span className="block truncate font-medium">
                          <TrackLink track={r.track} />
                        </span>
                      ) : r.album ? (
                        <span className="block truncate font-medium">
                          <AlbumLink album={r.album} />
                        </span>
                      ) : (
                        r.artist && (
                          <span className="block truncate font-medium">
                            <ArtistLink artist={r.artist} />
                          </span>
                        )
                      )}
                      {type !== "artists" && r.artist && (
                        <span className="text-muted-foreground block truncate text-sm">
                          <ArtistLink artist={r.artist} />
                        </span>
                      )}
                      {fav && (
                        <span className="text-muted-foreground block truncate text-xs md:hidden">
                          {t("result.likedMostByName", {
                            name: usernameOf(fav),
                          })}
                        </span>
                      )}
                    </Cell>
                    {type === "songs" && (
                      <Cell className="hidden truncate text-sm lg:block">
                        {r.album && <AlbumLink album={r.album} />}
                      </Cell>
                    )}
                    <Cell className="hidden truncate text-sm md:block">
                      {fav ? usernameOf(fav) : "–"}
                    </Cell>
                    {type === "songs" && r.track && (
                      <Cell>
                        <TrackOptions track={r.track} artistId={r.artist?.id} />
                      </Cell>
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        )}
      </Panel>
    </>
  );
}
