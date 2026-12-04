import { ListMusic } from "lucide-react";
import { api, PAGE_SIZE } from "@/api/endpoints";
import type { TopSong } from "@/api/types";
import { PlayCover } from "@/components/Cover";
import { AlbumLink, ArtistLink, TrackLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import {
  SelectableTrackList,
  TrackOptions,
  selectableRowClass,
  useTrackSelection,
} from "@/components/TrackSelection";
import {
  Cell,
  ColumnHeader,
  CountShare,
  DurationShare,
  RankCell,
  TopHeader,
} from "@/components/tops/TopCells";
import { TopListShell } from "@/components/tops/TopListShell";
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { DEFAULT_PLAYLIST_NB, usePlaylist } from "@/context/playlist-context";
import { useInfiniteList } from "@/hooks/use-infinite-list";
import { intervalToDisplay } from "@/lib/date";
import { formatTrackLength } from "@/lib/format";
import { intervalKey } from "@/lib/intervals";
import { cn } from "@/lib/utils";

const GRID =
  "grid-cols-[2rem_44px_minmax(0,1fr)_3.5rem_2rem] md:grid-cols-[2.5rem_44px_minmax(0,1fr)_3.5rem_4.5rem_8rem_2rem] lg:grid-cols-[2.5rem_44px_minmax(0,1.5fr)_minmax(0,1fr)_3.5rem_4.5rem_8rem_2rem]";

export default function TopSongs() {
  const { interval, user, guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const key = intervalKey(interval);
  const list = useInfiniteList<TopSong>(
    ["top-songs", key, user?.settings.metricUsed],
    (offset) => api.topSongs(interval.start, interval.end, PAGE_SIZE, offset),
  );
  const selection = useTrackSelection(
    list.items.map((i) => i.track.id),
    key,
  );

  const createPlaylist = () =>
    openPlaylist(
      {
        type: "top",
        nb: DEFAULT_PLAYLIST_NB,
        interval: {
          start: interval.start.getTime(),
          end: interval.end.getTime(),
        },
      },
      {
        suggestedName: `Top-Songs ${intervalToDisplay(interval.start, interval.end)}`,
      },
    );

  return (
    <>
      <PageHeader
        title="Top-Songs"
        subtitle="Die Songs, die du im gewählten Zeitraum am meisten gehört hast."
      />
      <TopListShell
        title="Rangliste"
        actions={
          !guest && list.items.length > 0 ? (
            <Button size="sm" variant="outline" onClick={createPlaylist}>
              <ListMusic className="mr-1.5 size-4" aria-hidden />
              Playlist erstellen
            </Button>
          ) : undefined
        }
        isLoading={list.isLoading}
        error={list.error}
        retry={() => void list.refetch()}
        isEmpty={list.items.length === 0}
        emptyTitle="Keine Songs in diesem Zeitraum"
        hasMore={list.hasMore}
        isFetchingMore={list.isFetchingMore}
        loadMore={list.loadMore}
      >
        <p className="text-muted-foreground px-2 pb-3 text-xs">
          Klicke Zeilen an, um sie auszuwählen (Strg/Cmd für mehrere, Umschalt
          für einen Bereich). Rechtsklick öffnet das Menü.
        </p>
        <SelectableTrackList
          label="Top-Songs"
          selection={selection}
          header={
            <TopHeader className={GRID}>
              <ColumnHeader className="text-right">#</ColumnHeader>
              <ColumnHeader>
                <span className="sr-only">Cover</span>
              </ColumnHeader>
              <ColumnHeader>Titel</ColumnHeader>
              <ColumnHeader className="hidden lg:block">Album</ColumnHeader>
              <ColumnHeader className="hidden text-right md:block">
                Dauer
              </ColumnHeader>
              <ColumnHeader className="text-right">Gehört</ColumnHeader>
              <ColumnHeader className="hidden text-right md:block">
                Gesamtzeit
              </ColumnHeader>
              <ColumnHeader>
                <span className="sr-only">Optionen</span>
              </ColumnHeader>
            </TopHeader>
          }
        >
          {list.items.map((item, index) => (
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
                </span>
              </Cell>
              <Cell className="hidden truncate text-sm lg:block">
                {item.album && <AlbumLink album={item.album} />}
              </Cell>
              <Cell className="tabular text-muted-foreground hidden text-right text-sm md:block">
                {formatTrackLength(item.track.duration_ms)}
              </Cell>
              <CountShare count={item.count} total={item.total_count} />
              <DurationShare
                ms={item.duration_ms}
                total={item.total_duration_ms}
                className="hidden md:block"
              />
              <Cell>
                <TrackOptions track={item.track} artistId={item.artist?.id} />
              </Cell>
            </div>
          ))}
        </SelectableTrackList>
      </TopListShell>
    </>
  );
}
