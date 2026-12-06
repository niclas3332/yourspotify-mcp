import { useTranslation } from "react-i18next";
import { api, PAGE_SIZE } from "@/api/endpoints";
import type { TopAlbum } from "@/api/types";
import { Cover } from "@/components/Cover";
import { AlbumLink, ArtistLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import {
  Cell,
  ColumnHeader,
  CountShare,
  DurationShare,
  RankCell,
  TopHeader,
} from "@/components/tops/TopCells";
import { TopListShell } from "@/components/tops/TopListShell";
import { useApp } from "@/context/app-context";
import { useInfiniteList } from "@/hooks/use-infinite-list";
import { intervalKey } from "@/lib/intervals";
import { cn } from "@/lib/utils";

const GRID =
  "grid-cols-[2rem_44px_minmax(0,1fr)_3.5rem] md:grid-cols-[2.5rem_44px_minmax(0,1fr)_4.5rem_8rem]";

export default function TopAlbums() {
  const { t } = useTranslation("stats");
  const { interval, user } = useApp();
  const list = useInfiniteList<TopAlbum>(
    ["top-albums", intervalKey(interval), user?.settings.metricUsed],
    (offset) => api.topAlbums(interval.start, interval.end, PAGE_SIZE, offset),
  );

  return (
    <>
      <PageHeader
        title={t("topAlbums.title")}
        subtitle={t("topAlbums.subtitle")}
      />
      <TopListShell
        title={t("ranking")}
        isLoading={list.isLoading}
        error={list.error}
        retry={() => void list.refetch()}
        isEmpty={list.items.length === 0}
        emptyTitle={t("topAlbums.empty")}
        hasMore={list.hasMore}
        isFetchingMore={list.isFetchingMore}
        loadMore={list.loadMore}
      >
        <div role="grid" aria-readonly aria-label={t("topAlbums.title")}>
          <TopHeader className={GRID}>
            <ColumnHeader className="text-right">#</ColumnHeader>
            <ColumnHeader>
              <span className="sr-only">{t("columns.cover")}</span>
            </ColumnHeader>
            <ColumnHeader>{t("columns.album")}</ColumnHeader>
            <ColumnHeader className="text-right">
              {t("columns.listened")}
            </ColumnHeader>
            <ColumnHeader className="hidden text-right md:block">
              {t("columns.totalTime")}
            </ColumnHeader>
          </TopHeader>
          <div role="rowgroup">
            {list.items.map((item, index) => (
              <div
                key={item.album.id}
                role="row"
                className={cn(
                  "hover:bg-accent/60 grid items-center gap-3 rounded-lg px-2 py-1.5 transition-colors",
                  GRID,
                )}
              >
                <RankCell rank={index + 1} />
                <Cell>
                  <Cover images={item.album.images} size={44} />
                </Cell>
                <Cell>
                  <span className="block truncate font-medium">
                    <AlbumLink album={item.album} />
                  </span>
                  <span className="text-muted-foreground block truncate text-sm">
                    {item.artist && <ArtistLink artist={item.artist} />}
                  </span>
                </Cell>
                <CountShare count={item.count} total={item.total_count} />
                <DurationShare
                  ms={item.duration_ms}
                  total={item.total_duration_ms}
                  className="hidden md:block"
                />
              </div>
            ))}
          </div>
        </div>
      </TopListShell>
    </>
  );
}
