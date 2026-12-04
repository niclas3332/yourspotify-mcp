import { useId, useState } from "react";
import { api, PAGE_SIZE } from "@/api/endpoints";
import type { HistoryItem } from "@/api/types";
import { PlayCover } from "@/components/Cover";
import { InfiniteSentinel } from "@/components/InfiniteSentinel";
import { AlbumLink, ArtistLinks, TrackLink } from "@/components/Links";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import {
  SelectableTrackList,
  TrackOptions,
  selectableRowClass,
  useTrackSelection,
} from "@/components/TrackSelection";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { useApp } from "@/context/app-context";
import { useInfiniteList } from "@/hooks/use-infinite-list";
import { DateFormatter } from "@/lib/date";
import { formatTrackLength } from "@/lib/format";
import { allTimeStart, intervalKey } from "@/lib/intervals";
import { isMacPlatform } from "@/lib/selection";
import { cn } from "@/lib/utils";

const GRID =
  "grid items-center gap-x-3 grid-cols-[40px_minmax(0,1fr)_32px] sm:grid-cols-[40px_minmax(0,1fr)_3.5rem_8.5rem_32px] lg:grid-cols-[40px_minmax(0,1.3fr)_minmax(0,1fr)_3.5rem_8.5rem_32px]";

interface HistoryProps {
  /** Fixed range instead of the global interval (no "Intervall folgen" switch), e.g. one calendar day. */
  fixedRange?: { start: Date; end: Date };
  title?: string;
  description?: string;
}

/** Listening history (gethistory), 20 per page, multi-select and "Zur Playlist hinzufügen". */
export function History({
  fixedRange,
  title = "Dein Verlauf",
  description,
}: HistoryProps = {}) {
  const { interval, user } = useApp();
  const [follow, setFollow] = useState(true);
  const switchId = useId();
  // "All" interval of the original when not following: first listen until now (fixed at mount).
  const [allEnd] = useState(() => new Date());
  const allStart = allTimeStart(user?.firstListenedAt, allEnd);
  const range =
    fixedRange ?? (follow ? interval : { start: allStart, end: allEnd });
  const key = fixedRange
    ? `fixed-${intervalKey(fixedRange)}`
    : follow
      ? intervalKey(interval)
      : `all-${intervalKey({ start: allStart, end: allEnd })}`;

  const list = useInfiniteList<HistoryItem>(["history", key], (offset) =>
    api.history(range.start, range.end, PAGE_SIZE, offset),
  );
  const selection = useTrackSelection(
    list.items.map((i) => i.track.id),
    key,
  );
  const mod = isMacPlatform() ? "⌘" : "Strg";

  return (
    <Panel
      id="history"
      title={title}
      description={
        description ??
        `Klick wählt einen Song, ${mod}+Klick fügt weitere hinzu, Umschalt+Klick wählt einen Bereich. Rechtsklick öffnet das Menü.`
      }
      actions={
        fixedRange ? undefined : (
          <div className="flex items-center gap-2">
            <Switch
              id={switchId}
              checked={follow}
              onCheckedChange={setFollow}
            />
            <Label
              htmlFor={switchId}
              className="text-sm font-normal whitespace-nowrap"
            >
              Intervall folgen
            </Label>
          </div>
        )
      }
      bodyClassName="px-2 sm:px-3"
    >
      {list.isLoading && (
        <Spinner className="px-3 py-6" label="Verlauf wird geladen …" />
      )}
      {list.isError && (
        <ErrorState
          className="px-3"
          error={list.error}
          retry={() => void list.refetch()}
        />
      )}
      {!list.isLoading && !list.isError && list.items.length === 0 && (
        <EmptyState className="px-3" title="Keine Songs in diesem Zeitraum">
          {fixedRange
            ? "An diesem Tag wurde nichts aufgezeichnet."
            : follow
              ? "Wähle einen längeren Zeitraum oder schalte „Intervall folgen“ aus, um deinen ganzen Verlauf zu sehen."
              : "Sobald du Musik auf Spotify hörst, erscheint sie hier nach ein paar Minuten."}
        </EmptyState>
      )}
      {list.items.length > 0 && (
        <>
          <SelectableTrackList
            label="Verlauf"
            selection={selection}
            header={
              <div
                role="row"
                className={cn(
                  GRID,
                  "text-muted-foreground border-b px-2 pb-2 text-xs",
                )}
              >
                {/* sr-only on the cell itself would take it out of the grid */}
                <span role="columnheader">
                  <span className="sr-only">Cover</span>
                </span>
                <span role="columnheader">Titel</span>
                <span role="columnheader" className="hidden lg:block">
                  Album
                </span>
                <span
                  role="columnheader"
                  className="hidden text-right sm:block"
                >
                  Dauer
                </span>
                <span
                  role="columnheader"
                  className="hidden text-right sm:block"
                >
                  Gehört
                </span>
                {/* sr-only on the cell itself would take it out of the grid */}
                <span role="columnheader">
                  <span className="sr-only">Optionen</span>
                </span>
              </div>
            }
          >
            {list.items.map((item, index) => (
              <HistoryRow
                key={`${item.played_at}-${index}`}
                item={item}
                rowProps={selection.rowProps(index)}
                selected={selection.isSelected(index)}
              />
            ))}
          </SelectableTrackList>
          <InfiniteSentinel
            onVisible={list.loadMore}
            loading={list.isFetchingMore}
            hasMore={list.hasMore}
          />
        </>
      )}
    </Panel>
  );
}

function HistoryRow({
  item,
  rowProps,
  selected,
}: {
  item: HistoryItem;
  rowProps: ReturnType<ReturnType<typeof useTrackSelection>["rowProps"]>;
  selected: boolean;
}) {
  const { track } = item;
  const album = track.full_album;
  const artists = track.full_artists ?? [];
  const playedAt = new Date(item.played_at);
  return (
    <div
      role="row"
      {...rowProps}
      className={cn(GRID, selectableRowClass(selected), "px-2 py-1.5")}
    >
      <div role="gridcell">
        <PlayCover
          trackId={track.id}
          trackName={track.name}
          images={album?.images}
          size={40}
        />
      </div>
      <div role="gridcell" className="min-w-0">
        <span className="block truncate font-medium">
          <TrackLink track={track} />
        </span>
        <div className="text-muted-foreground truncate text-sm">
          <ArtistLinks artists={artists} />
          <span className="sm:hidden">
            {" "}
            – {DateFormatter.listenedAt(playedAt)}
          </span>
        </div>
      </div>
      <div
        role="gridcell"
        className="text-muted-foreground hidden min-w-0 truncate text-sm lg:block"
      >
        {album && <AlbumLink album={album} />}
      </div>
      <div
        role="gridcell"
        className="text-muted-foreground tabular hidden text-right text-sm sm:block"
      >
        {formatTrackLength(track.duration_ms)}
      </div>
      <div
        role="gridcell"
        className="text-muted-foreground tabular hidden text-right text-sm sm:block"
      >
        <time dateTime={item.played_at}>
          {DateFormatter.listenedAt(playedAt)}
        </time>
      </div>
      <div role="gridcell" className="flex justify-end">
        <TrackOptions track={track} artistId={artists[0]?.id} />
      </div>
    </div>
  );
}
