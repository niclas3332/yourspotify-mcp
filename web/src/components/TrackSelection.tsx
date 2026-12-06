import {
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { ListPlus, MoreHorizontal, Play, X, Music2, Mic2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuLabel,
  ContextMenuTrigger,
} from "@/components/ui/context-menu";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useApp } from "@/context/app-context";
import { usePlaylist } from "@/context/playlist-context";
import { usePlay } from "@/hooks/use-play";
import {
  applySelection,
  modeFromEvent,
  type SelectMode,
} from "@/lib/selection";
import { cn } from "@/lib/utils";

/**
 * Selection state of a track list; resets when `resetKey` changes (e.g. interval).
 * `toggle`: a click (or tap) adds/removes the row instead of replacing the selection.
 */
export function useTrackSelection(
  trackIds: string[],
  resetKey: unknown,
  { toggle = false }: { toggle?: boolean } = {},
) {
  const [selected, setSelected] = useState<number[]>([]);
  const [lastKey, setLastKey] = useState(resetKey);
  const pointerType = useRef<string>("mouse");

  // Reset during render when the key changes (no effect, no extra paint with a stale selection).
  if (lastKey !== resetKey) {
    setLastKey(resetKey);
    setSelected([]);
  }

  const select = (index: number, mode: SelectMode) =>
    setSelected((s) => applySelection(s, index, mode));

  const ids: string[] = [];
  for (const i of selected) {
    const id = trackIds[i];
    if (id && !ids.includes(id)) ids.push(id);
  }

  return {
    selected,
    selectedIds: ids,
    isSelected: (i: number) => selected.includes(i),
    clear: () => setSelected([]),
    /** Replaces the selection (e.g. "alle Treffer auswählen"). */
    selectIndices: (indices: number[]) => setSelected(indices),
    rowProps: (index: number) => ({
      "aria-selected": selected.includes(index),
      tabIndex: 0,
      onPointerDown: (e: React.PointerEvent) => {
        pointerType.current = e.pointerType;
      },
      // Shift+click selects a range of rows: keep the browser from also
      // selecting text. Text stays selectable and copyable otherwise.
      onMouseDown: (e: MouseEvent) => {
        if (e.shiftKey) e.preventDefault();
      },
      onClick: (e: MouseEvent) => {
        if (pointerType.current === "touch" && !toggle) return;
        if ((e.target as HTMLElement).closest('a,button,[role="menuitem"]'))
          return;
        select(index, modeFromEvent(e, undefined, toggle));
      },
      onKeyDown: (e: KeyboardEvent) => {
        if (e.target !== e.currentTarget) return;
        if (e.key === " " || e.key === "Enter") {
          e.preventDefault();
          select(index, modeFromEvent(e, undefined, toggle));
        } else if (e.key === "Escape") {
          setSelected([]);
        } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
          e.preventDefault();
          const rows = (e.currentTarget.parentElement?.querySelectorAll(
            '[role="row"][tabindex]',
          ) ?? []) as NodeListOf<HTMLElement>;
          const list = Array.from(rows);
          const pos = list.indexOf(e.currentTarget as HTMLElement);
          list[pos + (e.key === "ArrowDown" ? 1 : -1)]?.focus();
        }
      },
      onContextMenu: () => select(index, "ifNotSelected"),
    }),
  };
}

interface ListProps {
  /** Accessible name of the list. */
  label: string;
  selection: ReturnType<typeof useTrackSelection>;
  header?: ReactNode;
  children: ReactNode;
  className?: string;
}

/**
 * Track rows with multi-select (click, Ctrl/Cmd+click, Shift+click, Space),
 * a context menu "Zur Playlist hinzufügen" and a selection bar.
 */
export function SelectableTrackList({
  label,
  selection,
  header,
  children,
  className,
}: ListProps) {
  const { t } = useTranslation("components");
  const { guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const count = selection.selectedIds.length;

  const addToPlaylist = () => {
    if (count === 0) return;
    openPlaylist({ type: "specific", songIds: selection.selectedIds });
  };

  const list = (
    <div
      role="grid"
      aria-label={label}
      aria-multiselectable
      className={className}
    >
      {header}
      <div role="rowgroup">{children}</div>
    </div>
  );

  return (
    <>
      {guest ? (
        list
      ) : (
        <ContextMenu>
          <ContextMenuTrigger asChild>{list}</ContextMenuTrigger>
          <ContextMenuContent>
            <ContextMenuLabel>
              {t("trackSelection.selected", { count })}
            </ContextMenuLabel>
            <ContextMenuItem onSelect={addToPlaylist} disabled={count === 0}>
              <ListPlus aria-hidden /> {t("trackSelection.addToPlaylist")}
            </ContextMenuItem>
          </ContextMenuContent>
        </ContextMenu>
      )}
      {count > 0 && (
        <div className="sticky bottom-4 z-20 mt-3 flex justify-center">
          <div
            role="status"
            className="bg-popover text-popover-foreground flex items-center gap-2 rounded-full border py-1.5 pr-1.5 pl-4 text-sm shadow-lg"
          >
            <span className="tabular font-medium">
              {t("trackSelection.selected", { count })}
            </span>
            {!guest && (
              <Button
                size="sm"
                className="h-8 rounded-full"
                onClick={addToPlaylist}
              >
                <ListPlus className="mr-1.5 size-4" aria-hidden />
                {t("trackSelection.addToPlaylist")}
              </Button>
            )}
            <Button
              size="icon"
              variant="ghost"
              className="size-8 rounded-full"
              onClick={selection.clear}
              aria-label={t("trackSelection.clearSelection")}
            >
              <X className="size-4" />
            </Button>
          </div>
        </div>
      )}
    </>
  );
}

/** Row classes for a selectable row. */
export function selectableRowClass(selected: boolean) {
  return cn(
    "group/row relative rounded-lg outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring",
    selected ? "bg-signal-soft" : "hover:bg-accent/60",
  );
}

/** "…" menu of a track row: play, add to playlist, open song/artist. */
export function TrackOptions({
  track,
  artistId,
}: {
  track: { id: string; name: string };
  artistId?: string;
}) {
  const { t } = useTranslation("components");
  const { guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const play = usePlay();
  const navigate = useNavigate();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="size-8 opacity-70 group-hover/row:opacity-100 focus-visible:opacity-100"
          aria-label={t("trackSelection.options", { name: track.name })}
        >
          <MoreHorizontal className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {!guest && (
          <DropdownMenuItem onSelect={() => void play(track.id, track.name)}>
            <Play aria-hidden /> {t("common:actions.play")}
          </DropdownMenuItem>
        )}
        {!guest && (
          <DropdownMenuItem
            onSelect={() =>
              openPlaylist({ type: "specific", songIds: [track.id] })
            }
          >
            <ListPlus aria-hidden /> {t("trackSelection.addToPlaylist")}
          </DropdownMenuItem>
        )}
        <DropdownMenuItem onSelect={() => navigate(`/song/${track.id}`)}>
          <Music2 aria-hidden /> {t("trackSelection.songStats")}
        </DropdownMenuItem>
        {artistId && (
          <DropdownMenuItem onSelect={() => navigate(`/artist/${artistId}`)}>
            <Mic2 aria-hidden /> {t("trackSelection.artistStats")}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
