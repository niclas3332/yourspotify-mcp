import { api, PAGE_SIZE } from "@/api/endpoints";
import type { TopArtist } from "@/api/types";
import { Cover } from "@/components/Cover";
import { ArtistLink } from "@/components/Links";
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
import { formatNumber } from "@/lib/format";
import { intervalKey } from "@/lib/intervals";
import { cn } from "@/lib/utils";

const GRID =
  "grid-cols-[2rem_44px_minmax(0,1fr)_3.5rem] md:grid-cols-[2.5rem_44px_minmax(0,1fr)_4.5rem_8rem] lg:grid-cols-[2.5rem_44px_minmax(0,1.2fr)_minmax(0,1fr)_4.5rem_8rem]";

export default function TopArtists() {
  const { interval, user } = useApp();
  const list = useInfiniteList<TopArtist>(
    ["top-artists", intervalKey(interval), user?.settings.metricUsed],
    (offset) => api.topArtists(interval.start, interval.end, PAGE_SIZE, offset),
  );

  return (
    <>
      <PageHeader
        title="Top-Artists"
        subtitle="Die Artists, die du im gewählten Zeitraum am meisten gehört hast."
      />
      <TopListShell
        title="Rangliste"
        isLoading={list.isLoading}
        error={list.error}
        retry={() => void list.refetch()}
        isEmpty={list.items.length === 0}
        emptyTitle="Keine Artists in diesem Zeitraum"
        hasMore={list.hasMore}
        isFetchingMore={list.isFetchingMore}
        loadMore={list.loadMore}
      >
        <div role="grid" aria-readonly aria-label="Top-Artists">
          <TopHeader className={GRID}>
            <ColumnHeader className="text-right">#</ColumnHeader>
            <ColumnHeader>
              <span className="sr-only">Bild</span>
            </ColumnHeader>
            <ColumnHeader>Artist</ColumnHeader>
            <ColumnHeader className="hidden lg:block">Genres</ColumnHeader>
            <ColumnHeader className="text-right">Gehört</ColumnHeader>
            <ColumnHeader className="hidden text-right md:block">
              Gesamtzeit
            </ColumnHeader>
          </TopHeader>
          <div role="rowgroup">
            {list.items.map((item, index) => {
              const genres = item.artist.genres?.join(", ") ?? "";
              return (
                <div
                  key={item.artist.id}
                  role="row"
                  className={cn(
                    "hover:bg-accent/60 grid items-center gap-3 rounded-lg px-2 py-1.5 transition-colors",
                    GRID,
                  )}
                >
                  <RankCell rank={index + 1} />
                  <Cell>
                    <Cover
                      images={item.artist.images}
                      size={44}
                      kind="artist"
                    />
                  </Cell>
                  <Cell>
                    <span className="block truncate font-medium">
                      <ArtistLink artist={item.artist} />
                    </span>
                    <span className="text-muted-foreground block truncate text-sm">
                      {formatNumber(item.differents)}{" "}
                      {item.differents === 1 ? "Song" : "verschiedene Songs"}
                    </span>
                  </Cell>
                  <Cell className="text-muted-foreground hidden truncate text-sm lg:block">
                    <span title={genres}>{genres || "–"}</span>
                  </Cell>
                  <CountShare count={item.count} total={item.total_count} />
                  <DurationShare
                    ms={item.duration_ms}
                    total={item.total_duration_ms}
                    className="hidden md:block"
                  />
                </div>
              );
            })}
          </div>
        </div>
      </TopListShell>
    </>
  );
}
