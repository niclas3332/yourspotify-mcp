import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate, useParams } from "react-router";
import {
  Archive,
  ArrowRightLeft,
  CopyX,
  RefreshCw,
  Trash2,
  X,
} from "lucide-react";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { CleanupTracksResponse, PlaylistRef } from "@/api/types";
import { ArchiveDialog } from "@/components/cleanup/ArchiveDialog";
import { CleanupTable } from "@/components/cleanup/CleanupTable";
import { FilterPanel } from "@/components/cleanup/FilterPanel";
import { RecentActions } from "@/components/cleanup/RecentActions";
import { Cover } from "@/components/Cover";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { SpotifyReconnect } from "@/components/SpotifyReconnect";
import { StatTile } from "@/components/StatTile";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { useTrackSelection } from "@/components/TrackSelection";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { ConfirmDialog, Segmented } from "@/pages/settings/parts";
import { toastActionError } from "@/lib/action-errors";
import { needsSpotifyReconnect } from "@/lib/auth";
import {
  DEFAULT_FILTERS,
  countLikedElsewhere,
  likedElsewhereHint,
  archiveBody,
  duplicateIds,
  evaluateTracks,
  formatBytes,
  saveArchiveChoice,
  skipDataState,
  sortTracks,
  summarize,
  type CleanupFilters,
  type SortDir,
  type SortKey,
  type StoredArchive,
} from "@/lib/cleanup";
import { DateFormatter } from "@/lib/date";
import { formatDuration, formatNumber, imageFromUrl } from "@/lib/format";
import { playlistName } from "@/lib/backups";

const LIKED = "liked";

export default function Cleanup() {
  const { t } = useTranslation("cleanup");
  const { sourceId = LIKED } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const sources = useQuery({
    queryKey: ["cleanup-sources"],
    queryFn: api.cleanupSources,
    staleTime: 5 * 60_000,
  });
  const tracks = useQuery({
    queryKey: ["cleanup-tracks", sourceId],
    queryFn: () => api.cleanupTracks(sourceId),
    // Loading a big source takes seconds and saves a backup on the server: no automatic refetch.
    staleTime: 10 * 60_000,
    refetchOnWindowFocus: false,
    retry: (count, err) => !needsSpotifyReconnect(err) && count < 1,
  });

  const [filters, setFilters] = useState<CleanupFilters>(DEFAULT_FILTERS);
  const [view, setView] = useState<"matches" | "all">("matches");
  const [sort, setSort] = useState<{ key: SortKey; dir: SortDir }>({
    key: "position",
    dir: "asc",
  });
  const [dialog, setDialog] = useState<"archive" | "remove" | "dedupe" | null>(
    null,
  );
  // "now" fixed per loaded data, so filters do not change while the page is open.
  const now = useMemo(
    () => new Date(tracks.dataUpdatedAt),
    [tracks.dataUpdatedAt],
  );

  const data = tracks.data;
  const source: PlaylistRef | undefined =
    data?.source ?? sources.data?.find((s) => s.id === sourceId);
  const allowDuplicates = data ? !data.source.isLiked : false;
  const evaluated = useMemo(
    () =>
      data
        ? evaluateTracks(
            data.tracks,
            filters,
            now,
            allowDuplicates,
            data.country,
          )
        : [],
    [data, filters, now, allowDuplicates],
  );
  const summary = useMemo(() => summarize(evaluated), [evaluated]);
  const rows = useMemo(
    () =>
      sortTracks(
        view === "matches" ? evaluated.filter((r) => r.match) : evaluated,
        sort.key,
        sort.dir,
      ),
    [evaluated, view, sort],
  );
  const dupIds = useMemo(
    () => (data && allowDuplicates ? duplicateIds(data.tracks) : []),
    [data, allowDuplicates],
  );
  const dupRows = data
    ? data.tracks.filter((t) => t.duplicateOf !== null).length
    : 0;

  const resetKey = `${sourceId}|${view}|${sort.key}|${sort.dir}|${JSON.stringify(filters)}|${tracks.dataUpdatedAt}`;
  const selection = useTrackSelection(
    rows.map((r) => r.item.track.id),
    resetKey,
    { toggle: true },
  );
  const count = selection.selectedIds.length;
  const elsewhereSelected = useMemo(() => {
    const ids = new Set(selection.selectedIds);
    return data
      ? countLikedElsewhere(
          data.tracks
            .filter((t) => ids.has(t.track.id))
            .map((item) => ({ item })),
        )
      : 0;
  }, [data, selection.selectedIds]);
  const matchIndices = rows.flatMap((r, i) => (r.match ? [i] : []));
  const skipState = data ? skipDataState(data.skipTrackerSince, now) : "ok";

  const invalidateAfterChange = () => {
    void queryClient.invalidateQueries({ queryKey: ["cleanup-tracks"] });
    void queryClient.invalidateQueries({ queryKey: ["cleanup-actions"] });
    void queryClient.invalidateQueries({ queryKey: ["cleanup-sources"] });
    void queryClient.invalidateQueries({ queryKey: ["playlists"] });
    void queryClient.invalidateQueries({ queryKey: ["backups"] });
  };

  const undo = async (actionId: number) => {
    try {
      const res = await api.cleanupUndo(actionId);
      toast.success(t("page.toast.restored", { count: res.restored }));
      invalidateAfterChange();
    } catch (err) {
      toastActionError(err, t("page.toast.undoError"));
      void queryClient.invalidateQueries({ queryKey: ["cleanup-actions"] });
    }
  };

  const apply = async (choice: StoredArchive | null) => {
    if (!data) return;
    const ids = selection.selectedIds;
    try {
      const res = await api.cleanupApply(
        data.source.id,
        ids,
        choice ? archiveBody(choice) : null,
      );
      if (choice) {
        saveArchiveChoice(
          data.source.id,
          res.archive
            ? { playlistId: res.archive.id, name: res.archive.name }
            : choice,
        );
      }
      // Show the result at once; the reload from Spotify follows in the background.
      const removed = new Set(ids);
      queryClient.setQueryData<CleanupTracksResponse>(
        ["cleanup-tracks", sourceId],
        (old) =>
          old
            ? {
                ...old,
                tracks: old.tracks.filter((t) => !removed.has(t.track.id)),
              }
            : old,
      );
      selection.clear();
      toast.success(
        t("page.toast.removed", {
          count: res.removed,
          source: playlistName(data.source),
        }),
        {
          description: res.archive
            ? t("page.toast.archivedIn", {
                archived: res.archived,
                archive: res.archive.name,
              })
            : t("page.toast.removedNoArchive"),
          duration: 15000,
          action: {
            label: t("common:actions.undo"),
            onClick: () => void undo(res.actionId),
          },
        },
      );
      invalidateAfterChange();
    } catch (err) {
      toastActionError(err, t("page.toast.moveError"));
      throw err;
    }
  };

  const dedupe = async () => {
    if (!data) return;
    try {
      const res = await api.cleanupDedupe(data.source.id, dupIds);
      toast.success(t("page.toast.deduped", { count: res.fixed }));
      invalidateAfterChange();
    } catch (err) {
      toastActionError(err, t("page.toast.dedupeError"));
    }
  };

  const reconnect =
    needsSpotifyReconnect(tracks.error) || needsSpotifyReconnect(sources.error);

  return (
    <>
      <PageHeader
        title={t("page.title")}
        subtitle={t("page.subtitle")}
        showInterval={false}
        actions={
          <div className="flex w-full items-center gap-2 sm:w-auto">
            <SourcePicker
              value={sourceId}
              current={source}
              sources={sources.data}
              loading={sources.isLoading}
              onChange={(id) =>
                navigate(
                  id === LIKED
                    ? "/cleanup"
                    : `/cleanup/${encodeURIComponent(id)}`,
                )
              }
            />
            <Button
              variant="outline"
              size="icon"
              onClick={() => void tracks.refetch()}
              disabled={tracks.isFetching}
              aria-label={t("page.reload")}
              title={t("page.reload")}
            >
              <RefreshCw
                className={tracks.isFetching ? "size-4 animate-spin" : "size-4"}
                aria-hidden
              />
            </Button>
          </div>
        }
      />

      <div className="grid gap-6">
        {reconnect && (
          <SpotifyReconnect error={tracks.error ?? sources.error} />
        )}
        {sources.error && !reconnect && (
          <ErrorState
            error={sources.error}
            retry={() => void sources.refetch()}
          />
        )}

        {tracks.isLoading && (
          <LoadingPanel name={source && playlistName(source)} />
        )}
        {tracks.error && !data && !reconnect && (
          <Panel>
            <ErrorState
              error={tracks.error}
              retry={() => void tracks.refetch()}
            />
          </Panel>
        )}

        {data && (
          <>
            <FilterPanel
              filters={filters}
              onChange={setFilters}
              allowDuplicates={allowDuplicates}
              duplicateCount={dupRows}
              country={data?.country}
              unavailableCount={
                data ? data.tracks.filter((t) => !t.playable).length : 0
              }
            />

            {filters.skipped && skipState !== "ok" && (
              <p className="bg-signal-soft text-signal rounded-lg px-4 py-2.5 text-sm">
                {skipState === "none"
                  ? t("page.skipDataNone")
                  : t("page.skipDataRecent", {
                      date: DateFormatter.longDate(
                        new Date(data.skipTrackerSince!),
                      ),
                    })}
              </p>
            )}

            <section
              aria-label={t("page.summary")}
              className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4"
            >
              <StatTile
                label={t("page.stats.source")}
                value={formatNumber(summary.total)}
                secondary={formatDuration(summary.durationBefore)}
              />
              <StatTile
                label={t("page.stats.matches")}
                value={formatNumber(summary.matches)}
                secondary={
                  summary.total > 0
                    ? t("page.stats.matchesShare", {
                        percent: Math.round(
                          (summary.matches / summary.total) * 100,
                        ),
                      })
                    : undefined
                }
              />
              <StatTile
                label={t("page.stats.before")}
                value={t("page.stats.about", {
                  size: formatBytes(summary.bytesBefore),
                })}
                secondary={formatDuration(summary.durationBefore)}
              />
              <StatTile
                label={t("page.stats.after")}
                value={t("page.stats.about", {
                  size: formatBytes(summary.bytesAfter),
                })}
                secondary={t("page.stats.afterSecondary", {
                  duration: formatDuration(summary.durationAfter),
                  size: formatBytes(summary.bytesBefore - summary.bytesAfter),
                })}
              />
            </section>
            <p className="text-muted-foreground -mt-3 text-xs">
              {t("page.sizeNote")}
            </p>

            {allowDuplicates && dupIds.length > 0 && (
              <div className="bg-card flex flex-wrap items-center gap-3 rounded-xl border px-5 py-3 text-sm">
                <CopyX className="text-signal size-5 shrink-0" aria-hidden />
                <p className="min-w-0 flex-1">
                  {t("page.duplicates.banner", {
                    songs: t("page.duplicates.songs", {
                      count: dupIds.length,
                    }),
                    entries: t("page.duplicates.entries", { count: dupRows }),
                  })}
                </p>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => setDialog("dedupe")}
                >
                  {t("page.dedupeButton")}
                </Button>
              </div>
            )}

            <Panel
              title={
                view === "matches" ? t("page.matches") : t("page.allSongs")
              }
              description={t("page.selectionHint")}
              bodyClassName="px-2 sm:px-3"
            >
              <div className="flex flex-wrap items-center gap-2 px-2 pb-3">
                <Segmented
                  label={t("page.view")}
                  value={view}
                  onChange={setView}
                  options={[
                    {
                      value: "matches",
                      label: t("page.viewMatches", {
                        n: formatNumber(summary.matches),
                      }),
                    },
                    {
                      value: "all",
                      label: t("page.viewAll", {
                        n: formatNumber(summary.total),
                      }),
                    },
                  ]}
                />
                <Button
                  size="sm"
                  variant="outline"
                  disabled={matchIndices.length === 0}
                  onClick={() => selection.selectIndices(matchIndices)}
                >
                  {t("page.allMatches")}
                </Button>
              </div>
              {rows.length === 0 ? (
                <EmptyState
                  className="px-3"
                  title={
                    view === "matches"
                      ? t("page.empty.matchesTitle")
                      : t("page.empty.sourceTitle")
                  }
                >
                  {view === "matches"
                    ? t("page.empty.matches")
                    : t("page.empty.source")}
                </EmptyState>
              ) : (
                <CleanupTable
                  key={resetKey}
                  rows={rows}
                  sort={sort}
                  onSort={setSort}
                  selection={selection}
                  skipOnlySource={filters.skipOnlySource}
                  skipIncludeHistory={filters.skipIncludeHistory}
                  contextSince={data.contextSince}
                />
              )}
              {count > 0 && (
                <div className="sticky bottom-4 z-20 mt-3 flex justify-center">
                  <div
                    role="status"
                    className="bg-popover text-popover-foreground flex flex-wrap items-center gap-2 rounded-2xl border py-1.5 pr-1.5 pl-4 text-sm shadow-lg sm:rounded-full"
                  >
                    <span className="tabular font-medium">
                      {t("page.selected", { count })}
                    </span>
                    {elsewhereSelected > 0 && (
                      <span
                        className="text-muted-foreground inline-flex items-center gap-1 text-xs"
                        title={likedElsewhereHint()}
                      >
                        <ArrowRightLeft className="size-3.5" aria-hidden />
                        {t("page.elsewhereSelected", { n: elsewhereSelected })}
                      </span>
                    )}
                    <Button
                      size="sm"
                      className="h-8 rounded-full"
                      onClick={() => setDialog("archive")}
                    >
                      <Archive className="mr-1.5 size-4" aria-hidden />
                      {t("page.archiveButton")}
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-bad hover:text-bad h-8 rounded-full"
                      onClick={() => setDialog("remove")}
                    >
                      <Trash2 className="mr-1.5 size-4" aria-hidden />
                      {t("page.removeOnly")}
                    </Button>
                    <Button
                      size="icon"
                      variant="ghost"
                      className="size-8 rounded-full"
                      onClick={selection.clear}
                      aria-label={t("page.clearSelection")}
                    >
                      <X className="size-4" />
                    </Button>
                  </div>
                </div>
              )}
            </Panel>
          </>
        )}

        <RecentActions onUndo={undo} />
      </div>

      {dialog === "archive" && data && (
        <ArchiveDialog
          source={data.source}
          count={count}
          likedElsewhere={elsewhereSelected}
          onClose={() => setDialog(null)}
          onMove={apply}
          onRemoveOnly={() => setDialog("remove")}
        />
      )}
      {data && (
        <ConfirmDialog
          open={dialog === "remove"}
          destructive
          title={t("page.removeDialog.title", { count })}
          description={`${t("page.removeDialog.description", { source: playlistName(data.source) })}${elsewhereSelected > 0 ? ` ${t("page.removeDialog.elsewhere", { n: elsewhereSelected })}` : ""}`}
          confirmLabel={t("page.removeDialog.confirm")}
          onConfirm={() => apply(null).catch(() => undefined)}
          onClose={() => setDialog(null)}
        />
      )}
      {data && (
        <ConfirmDialog
          open={dialog === "dedupe"}
          title={t("page.dedupeDialog.title")}
          description={t("page.dedupeDialog.description", {
            count: dupRows,
            source: playlistName(data.source),
          })}
          confirmLabel={t("page.dedupeDialog.confirm")}
          onConfirm={dedupe}
          onClose={() => setDialog(null)}
        />
      )}
    </>
  );
}

function SourcePicker({
  value,
  current,
  sources,
  loading,
  onChange,
}: {
  value: string;
  current: PlaylistRef | undefined;
  sources: PlaylistRef[] | undefined;
  loading: boolean;
  onChange: (id: string) => void;
}) {
  const { t } = useTranslation("cleanup");
  // While the list loads, show the current source as the only entry.
  const items = sources ?? (current ? [current] : []);
  return (
    <Select
      value={value}
      onValueChange={onChange}
      disabled={loading && !current}
    >
      <SelectTrigger
        className="w-full sm:w-72"
        aria-label={t("page.pickSource")}
      >
        <SelectValue
          placeholder={
            loading ? t("page.loadingSources") : t("page.pickSource")
          }
        />
      </SelectTrigger>
      <SelectContent position="popper" className="max-h-80">
        {items.map((s) => (
          <SelectItem key={s.id} value={s.id}>
            <span className="flex min-w-0 items-center gap-2">
              <Cover images={imageFromUrl(s.image)} size={24} />
              <span className="truncate">{playlistName(s)}</span>
              {s.trackCount > 0 && (
                <span className="text-muted-foreground tabular text-xs">
                  {formatNumber(s.trackCount)}
                </span>
              )}
            </span>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function LoadingPanel({ name }: { name?: string }) {
  const { t } = useTranslation("cleanup");
  return (
    <Panel>
      <Spinner
        className="py-2"
        label={name ? t("page.loadingNamed", { name }) : t("page.loading")}
      />
      <div className="mt-4 grid gap-3" aria-hidden>
        {Array.from({ length: 6 }, (_, i) => (
          <div key={i} className="flex items-center gap-3">
            <Skeleton className="size-10 rounded-[6px]" />
            <div className="grid flex-1 gap-1.5">
              <Skeleton className="h-4 w-1/3" />
              <Skeleton className="h-3 w-1/4" />
            </div>
            <Skeleton className="h-4 w-24" />
          </div>
        ))}
      </div>
    </Panel>
  );
}
