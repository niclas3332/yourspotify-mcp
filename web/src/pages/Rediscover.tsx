import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router";
import { ListMusic } from "lucide-react";
import { api } from "@/api/endpoints";
import { PresetNumber } from "@/components/PresetNumber";
import { PlayCover } from "@/components/Cover";
import { InfiniteSentinel } from "@/components/InfiniteSentinel";
import { AlbumLink, ArtistLink, TrackLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import {
  SelectableTrackList,
  TrackOptions,
  selectableRowClass,
  useTrackSelection,
} from "@/components/TrackSelection";
import {
  Cell,
  ColumnHeader,
  RankCell,
  TopHeader,
} from "@/components/tops/TopCells";
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { usePlaylist } from "@/context/playlist-context";
import { DateFormatter, relativeTime } from "@/lib/date";
import { formatDuration, formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";

/** Page size of GET /api/rediscover (server allows nb ≤ 100). */
const NB = 50;
const DEFAULT_DAYS = 90;
const DEFAULT_MIN_PLAYS = 5;

const GRID =
  "grid-cols-[2rem_44px_minmax(0,1fr)_3.5rem_2rem] md:grid-cols-[2.5rem_44px_minmax(0,1fr)_4rem_7rem_7rem_2rem] xl:grid-cols-[2.5rem_44px_minmax(0,1.4fr)_minmax(0,1fr)_4rem_7rem_7rem_2rem]";

function clampInt(
  value: string | null,
  min: number,
  max: number,
  fallback: number,
): number {
  const n = Math.floor(Number(value));
  return value !== null && Number.isFinite(n)
    ? Math.max(min, Math.min(max, n))
    : fallback;
}

export default function Rediscover() {
  const { t } = useTranslation("rediscover");
  const { guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const [params, setParams] = useSearchParams();
  const days = clampInt(params.get("days"), 1, 3650, DEFAULT_DAYS);
  const minPlays = clampInt(
    params.get("minPlays"),
    1,
    100000,
    DEFAULT_MIN_PLAYS,
  );

  const setParam = (key: "days" | "minPlays", value: number) => {
    const next = new URLSearchParams(params);
    next.set(key, String(value));
    setParams(next, { replace: true });
  };

  const q = useInfiniteQuery({
    queryKey: ["rediscover", days, minPlays],
    queryFn: ({ pageParam }) => api.rediscover(days, minPlays, NB, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.length < NB ? undefined : pages.length * NB,
    placeholderData: keepPreviousData,
  });
  const items = useMemo(() => q.data?.pages.flat() ?? [], [q.data]);
  const selection = useTrackSelection(
    items.map((i) => i.track.id),
    `${days}-${minPlays}`,
  );

  const saveAsPlaylist = () => {
    const ids =
      selection.selectedIds.length > 0
        ? selection.selectedIds
        : items.map((i) => i.track.id);
    openPlaylist(
      { type: "specific", songIds: ids },
      { suggestedName: t("playlistName", { days }) },
    );
  };

  return (
    <>
      <PageHeader
        title={t("title")}
        subtitle={t("subtitle")}
        showInterval={false}
      />

      <div className="grid gap-6">
        <Panel>
          <div className="flex flex-wrap gap-x-10 gap-y-4">
            <div className="grid gap-2">
              <p className="text-sm font-medium">{t("days.title")}</p>
              <PresetNumber
                label={t("days.label")}
                value={days}
                presets={[30, 90, 180, 365]}
                onChange={(v) => setParam("days", v)}
                unit={t("days.unit")}
                min={1}
                max={3650}
              />
            </div>
            <div className="grid gap-2">
              <p className="text-sm font-medium">{t("minPlays.title")}</p>
              <PresetNumber
                label={t("minPlays.label")}
                value={minPlays}
                presets={[3, 5, 10, 25]}
                onChange={(v) => setParam("minPlays", v)}
                unit={t("minPlays.unit")}
                min={1}
                max={100000}
              />
            </div>
          </div>
        </Panel>

        <Panel
          title={t("list.title")}
          description={t("list.description")}
          bodyClassName="px-2 sm:px-3"
          actions={
            !guest && items.length > 0 ? (
              <Button size="sm" variant="outline" onClick={saveAsPlaylist}>
                <ListMusic className="mr-1.5 size-4" aria-hidden />
                {t("saveAsPlaylist")}
                <span className="text-muted-foreground tabular ml-1 hidden sm:inline">
                  (
                  {selection.selectedIds.length > 0
                    ? t("selected", { count: selection.selectedIds.length })
                    : t("songs", { count: items.length })}
                  )
                </span>
              </Button>
            ) : undefined
          }
        >
          {q.isLoading && <Spinner className="px-3 py-8" />}
          {q.error && items.length === 0 && (
            <div className="px-3">
              <ErrorState error={q.error} retry={() => void q.refetch()} />
            </div>
          )}
          {!q.isLoading && !q.error && items.length === 0 && (
            <EmptyState className="px-3" title={t("empty.title")}>
              {t("empty.text", {
                minPlays: formatNumber(minPlays),
                days: formatNumber(days),
              })}
            </EmptyState>
          )}
          {items.length > 0 && (
            <div
              className={cn(
                "transition-opacity",
                q.isPlaceholderData && "opacity-60",
              )}
            >
              <SelectableTrackList
                label={t("title")}
                selection={selection}
                header={
                  <TopHeader className={GRID}>
                    <ColumnHeader className="text-right">#</ColumnHeader>
                    <ColumnHeader>
                      <span className="sr-only">{t("columns.cover")}</span>
                    </ColumnHeader>
                    <ColumnHeader>{t("columns.title")}</ColumnHeader>
                    <ColumnHeader className="hidden xl:block">
                      {t("columns.album")}
                    </ColumnHeader>
                    <ColumnHeader className="text-right">
                      {t("columns.plays")}
                    </ColumnHeader>
                    <ColumnHeader className="hidden md:block">
                      {t("columns.firstPlayed")}
                    </ColumnHeader>
                    <ColumnHeader className="hidden md:block">
                      {t("columns.lastPlayed")}
                    </ColumnHeader>
                    <ColumnHeader>
                      <span className="sr-only">{t("columns.options")}</span>
                    </ColumnHeader>
                  </TopHeader>
                }
              >
                {items.map((item, index) => {
                  const first = new Date(item.firstPlayedAt);
                  const last = new Date(item.lastPlayedAt);
                  return (
                    <div
                      key={item.track.id}
                      role="row"
                      {...selection.rowProps(index)}
                      className={cn(
                        selectableRowClass(selection.isSelected(index)),
                        "grid items-center gap-3 px-2 py-1.5",
                        GRID,
                      )}
                    >
                      <RankCell rank={index + 1} />
                      <Cell>
                        <PlayCover
                          trackId={item.track.id}
                          trackName={item.track.name}
                          images={item.album?.images}
                          size={44}
                        />
                      </Cell>
                      <Cell>
                        <span className="block truncate font-medium">
                          <TrackLink track={item.track} />
                        </span>
                        <span className="text-muted-foreground block truncate text-sm">
                          {item.artist && <ArtistLink artist={item.artist} />}
                          <span className="md:hidden">
                            {" "}
                            {t("lastPlayedShort", { time: relativeTime(last) })}
                          </span>
                        </span>
                      </Cell>
                      <Cell className="hidden truncate text-sm xl:block">
                        {item.album && <AlbumLink album={item.album} />}
                      </Cell>
                      <Cell className="text-right">
                        <span className="tabular block text-sm font-medium">
                          {formatNumber(item.count)}
                        </span>
                        <span className="tabular text-muted-foreground hidden text-xs sm:block">
                          {formatDuration(item.duration_ms)}
                        </span>
                      </Cell>
                      <Cell className="text-muted-foreground tabular hidden text-sm md:block">
                        <time dateTime={item.firstPlayedAt}>
                          {DateFormatter.dayMonthYear(first)}
                        </time>
                      </Cell>
                      <Cell className="text-muted-foreground hidden text-sm md:block">
                        <time
                          dateTime={item.lastPlayedAt}
                          title={DateFormatter.dateTime(last)}
                        >
                          {relativeTime(last)}
                        </time>
                      </Cell>
                      <Cell>
                        <TrackOptions
                          track={item.track}
                          artistId={item.artist?.id}
                        />
                      </Cell>
                    </div>
                  );
                })}
              </SelectableTrackList>
              <InfiniteSentinel
                onVisible={() => {
                  if (q.hasNextPage && !q.isFetchingNextPage)
                    void q.fetchNextPage();
                }}
                loading={q.isFetchingNextPage}
                hasMore={Boolean(q.hasNextPage)}
              />
            </div>
          )}
        </Panel>
      </div>
    </>
  );
}
