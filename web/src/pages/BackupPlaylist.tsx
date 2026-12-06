import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useParams } from "react-router";
import {
  ArrowLeft,
  Download,
  ExternalLink,
  ArchiveRestore,
  Loader2,
  Undo2,
} from "lucide-react";
import { toast } from "sonner";
import { ApiError, apiUrl } from "@/api/client";
import { api } from "@/api/endpoints";
import type { BackupPlaylist, BackupVersion } from "@/api/types";
import { Badge } from "@/components/backups/Badge";
import { TrackRefList } from "@/components/backups/TrackRefList";
import { Cover } from "@/components/Cover";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { SpotifyReconnect } from "@/components/SpotifyReconnect";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { Button, buttonVariants } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { toastActionError } from "@/lib/action-errors";
import { needsSpotifyReconnect } from "@/lib/auth";
import {
  metaChanges,
  onlyDetailsChanged,
  otherItemType,
  playlistName,
  readdBlockedReason,
} from "@/lib/backups";
import { DateFormatter, relativeTime } from "@/lib/date";
import { formatDuration, formatNumber, imageFromUrl } from "@/lib/format";
import { cn } from "@/lib/utils";

export default function BackupPlaylist() {
  const { t } = useTranslation("backups");
  const { playlistId = "", versionId } = useParams();
  const q = useQuery({
    queryKey: ["backup", playlistId],
    queryFn: () => api.backup(playlistId),
  });
  const data = q.data;
  const selectedId = versionId ? Number(versionId) : data?.versions[0]?.id;
  const notFound = q.error instanceof ApiError && q.error.status === 404;

  return (
    <>
      <PageHeader
        title={data ? playlistName(data.playlist) : t("playlist.fallbackTitle")}
        leading={
          data && <Cover images={imageFromUrl(data.playlist.image)} size={64} />
        }
        subtitle={
          data && (
            <PlaylistMeta
              playlist={data.playlist}
              versions={data.versions.length}
            />
          )
        }
        showInterval={false}
        actions={
          <div className="flex flex-wrap gap-2">
            <Button asChild variant="outline" size="sm">
              <Link to="/backups">
                <ArrowLeft className="mr-1.5 size-4" aria-hidden />
                {t("playlist.allBackups")}
              </Link>
            </Button>
            {data?.playlist.url && !data.playlist.deleted && (
              <Button asChild variant="outline" size="sm">
                <a href={data.playlist.url} target="_blank" rel="noreferrer">
                  <ExternalLink className="mr-1.5 size-4" aria-hidden />
                  {t("playlist.openInSpotify")}
                </a>
              </Button>
            )}
          </div>
        }
      />

      {q.isLoading && (
        <Spinner className="py-6" label={t("playlist.loading")} />
      )}
      {notFound && (
        <Panel>
          <EmptyState title={t("playlist.notFoundTitle")}>
            {t("playlist.notFoundText")}
          </EmptyState>
        </Panel>
      )}
      {q.error &&
        !notFound &&
        (needsSpotifyReconnect(q.error) ? (
          <SpotifyReconnect error={q.error} />
        ) : (
          <ErrorState error={q.error} retry={() => void q.refetch()} />
        ))}

      {data && (
        <div className="grid gap-6">
          {data.playlist.deleted && (
            <p className="bg-signal-soft text-signal rounded-lg px-4 py-2.5 text-sm">
              {t("playlist.deletedNotice")}
            </p>
          )}
          {data.versions.length === 0 ? (
            <Panel>
              <EmptyState title={t("playlist.noVersions")}>
                {data.playlist.readable
                  ? t("playlist.noVersionsReadable")
                  : t("playlist.noVersionsNotReadable")}
              </EmptyState>
            </Panel>
          ) : (
            <div className="grid items-start gap-6 lg:grid-cols-[20rem_minmax(0,1fr)]">
              <Timeline
                playlistId={playlistId}
                versions={data.versions}
                selectedId={selectedId}
              />
              {selectedId !== undefined && (
                <VersionDetail
                  playlist={data.playlist}
                  versionId={selectedId}
                  previous={
                    data.versions[
                      data.versions.findIndex((v) => v.id === selectedId) + 1
                    ]
                  }
                />
              )}
            </div>
          )}
        </div>
      )}
    </>
  );
}

function PlaylistMeta({
  playlist: p,
  versions,
}: {
  playlist: BackupPlaylist;
  versions: number;
}) {
  const { t } = useTranslation("backups");
  return (
    <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
      {p.deleted && <Badge tone="bad">{t("playlist.deleted")}</Badge>}
      <span>
        {[
          p.owner && !p.isLiked
            ? t("playlist.owner", { name: p.owner.name })
            : null,
          t("playlist.songs", {
            n: formatNumber(p.trackCount),
            count: p.trackCount,
          }),
          t("playlist.versions", {
            count: versions,
            n: formatNumber(versions),
          }),
          p.lastCheckedAt
            ? t("playlist.lastChecked", {
                time: relativeTime(new Date(p.lastCheckedAt)),
              })
            : null,
        ]
          .filter(Boolean)
          .join(" · ")}
      </span>
    </span>
  );
}

function Timeline({
  playlistId,
  versions,
  selectedId,
}: {
  playlistId: string;
  versions: BackupVersion[];
  selectedId: number | undefined;
}) {
  const { t } = useTranslation("backups");
  return (
    <Panel
      title={t("timeline.title")}
      description={t("timeline.description")}
      bodyClassName="px-2 sm:px-3"
      className="lg:sticky lg:top-6"
    >
      <ol className="grid gap-0.5">
        {versions.map((v, i) => {
          const active = v.id === selectedId;
          const taken = new Date(v.takenAt);
          // versions are newest first: the previous version is the next entry
          const changes = metaChanges(v, versions[i + 1]);
          return (
            <li key={v.id}>
              <Link
                to={`/backups/${encodeURIComponent(playlistId)}/${v.id}`}
                aria-current={active ? "true" : undefined}
                className={cn(
                  "relative grid gap-0.5 rounded-lg py-2 pr-2 pl-6 transition-colors",
                  active ? "bg-signal-soft" : "hover:bg-accent/60",
                )}
              >
                <span
                  className={cn(
                    "absolute top-3.5 left-2 size-2 rounded-full",
                    active ? "bg-primary" : "bg-muted-foreground/40",
                  )}
                  aria-hidden
                />
                <span className="flex flex-wrap items-center gap-1.5">
                  <time dateTime={v.takenAt} className="text-sm font-medium">
                    {DateFormatter.dateTime(taken)}
                  </time>
                  {v.first ? (
                    <Badge>{t("timeline.first")}</Badge>
                  ) : onlyDetailsChanged(v) ? (
                    <Badge>{t("timeline.onlyDetails")}</Badge>
                  ) : (
                    <>
                      {v.added > 0 && (
                        <Badge tone="good">+{formatNumber(v.added)}</Badge>
                      )}
                      {v.removed > 0 && (
                        <Badge tone="bad">−{formatNumber(v.removed)}</Badge>
                      )}
                    </>
                  )}
                </span>
                <span className="text-muted-foreground truncate text-xs">
                  {t("timeline.songsAgo", {
                    n: formatNumber(v.trackCount),
                    count: v.trackCount,
                    time: relativeTime(taken),
                  })}
                </span>
                {changes.length > 0 && (
                  <span className="text-muted-foreground text-xs">
                    {changes.join(" · ")}
                  </span>
                )}
              </Link>
            </li>
          );
        })}
      </ol>
    </Panel>
  );
}

function VersionDetail({
  playlist,
  versionId,
  previous,
}: {
  playlist: BackupPlaylist;
  versionId: number;
  previous: BackupVersion | undefined;
}) {
  const { t } = useTranslation("backups");
  const queryClient = useQueryClient();
  const q = useQuery({
    queryKey: ["backup-version", playlist.id, versionId],
    queryFn: () => api.backupVersion(playlist.id, versionId),
    staleTime: Infinity,
  });
  const [busy, setBusy] = useState<"new" | "readd" | null>(null);
  const data = q.data;

  const restoreNew = async () => {
    setBusy("new");
    try {
      const res = await api.restoreNew(playlist.id, versionId);
      const url = res.playlist.url;
      toast.success(t("version.toast.created", { name: res.playlist.name }), {
        description: t("version.toast.createdDescription", {
          n: formatNumber(
            res.playlist.trackCount || (data?.version.trackCount ?? 0),
          ),
          count: res.playlist.trackCount || (data?.version.trackCount ?? 0),
        }),
        duration: 15000,
        action: url
          ? {
              label: t("playlist.openInSpotify"),
              onClick: () => window.open(url, "_blank", "noopener"),
            }
          : undefined,
      });
      void queryClient.invalidateQueries({ queryKey: ["playlists"] });
      void queryClient.invalidateQueries({ queryKey: ["backups"] });
    } catch (err) {
      toastActionError(err, t("version.toast.restoreError"));
    } finally {
      setBusy(null);
    }
  };

  const readd = async () => {
    setBusy("readd");
    try {
      const res = await api.restoreReadd(playlist.id, versionId);
      toast.success(
        res.added === 0
          ? t("version.toast.readdNothing")
          : playlist.isLiked
            ? t("version.toast.readdLiked", { count: res.added })
            : t("version.toast.readdAdded", {
                count: res.added,
                name: playlistName(playlist),
              }),
      );
      void queryClient.invalidateQueries({ queryKey: ["backups"] });
      void queryClient.invalidateQueries({ queryKey: ["backup", playlist.id] });
    } catch (err) {
      toastActionError(err, t("version.toast.readdError"));
    } finally {
      setBusy(null);
    }
  };

  if (q.isLoading)
    return <Spinner className="py-6" label={t("version.loading")} />;
  if (q.error || !data)
    return <ErrorState error={q.error} retry={() => void q.refetch()} />;

  const v = data.version;
  const readdHint = readdBlockedReason(playlist, data.removed.length);
  const changes = metaChanges(v, previous);
  const otherItems = v.meta?.otherItems ?? [];
  const exportUrl = (format: "csv" | "json") =>
    apiUrl(api.backupExportPath(playlist.id, versionId), { format });
  const defaultTab =
    v.first || (data.added.length === 0 && data.removed.length === 0)
      ? "all"
      : "changes";

  return (
    <div className="grid gap-6">
      <Panel
        title={t("version.title", {
          date: DateFormatter.dateTime(new Date(v.takenAt)),
        })}
        description={
          <>
            {t("version.summary", {
              name: v.name,
              n: formatNumber(v.trackCount),
              count: v.trackCount,
              duration: formatDuration(v.durationMs),
            })}
            {!v.first &&
              (onlyDetailsChanged(v) ? (
                <> · {t("version.onlyDetails")}</>
              ) : (
                <>
                  {" "}
                  ·{" "}
                  {t("version.diff", {
                    added: formatNumber(v.added),
                    removed: formatNumber(v.removed),
                  })}
                </>
              ))}
            {changes.length > 0 && (
              <span className="block">
                {t("version.also", { changes: changes.join(" · ") })}
              </span>
            )}
            {v.meta?.description && (
              <span className="block italic">
                {t("version.quoted", { text: v.meta.description })}
              </span>
            )}
          </>
        }
      >
        <div className="flex flex-wrap gap-2">
          <Button
            size="sm"
            onClick={() => void restoreNew()}
            disabled={busy !== null}
          >
            {busy === "new" ? (
              <Loader2 className="mr-1.5 size-4 animate-spin" aria-hidden />
            ) : (
              <ArchiveRestore className="mr-1.5 size-4" aria-hidden />
            )}
            {t("version.restoreNew")}
          </Button>
          <Button
            size="sm"
            variant="outline"
            onClick={() => void readd()}
            disabled={busy !== null || readdHint !== undefined}
            title={readdHint}
          >
            {busy === "readd" ? (
              <Loader2 className="mr-1.5 size-4 animate-spin" aria-hidden />
            ) : (
              <Undo2 className="mr-1.5 size-4" aria-hidden />
            )}
            {playlist.isLiked ? t("version.readdLiked") : t("version.readd")}
            {data.removed.length > 0 &&
              ` (${formatNumber(data.removed.length)})`}
          </Button>
          <a
            href={exportUrl("csv")}
            download
            className={buttonVariants({ variant: "ghost", size: "sm" })}
          >
            <Download className="mr-1.5 size-4" aria-hidden />
            {t("version.exportCsv")}
          </a>
          <a
            href={exportUrl("json")}
            download
            className={buttonVariants({ variant: "ghost", size: "sm" })}
          >
            <Download className="mr-1.5 size-4" aria-hidden />
            {t("version.exportJson")}
          </a>
        </div>
        {readdHint && data.removed.length > 0 && (
          <p className="text-muted-foreground mt-2 text-xs">{readdHint}</p>
        )}
        <p className="text-muted-foreground mt-2 text-xs">
          {t("version.restoreHint")}
        </p>
      </Panel>

      {otherItems.length > 0 && (
        <Panel
          title={t("version.otherItems")}
          description={t("version.otherItemsDescription")}
        >
          <ul className="grid gap-1.5 text-sm">
            {otherItems.map((o, i) => (
              <li
                key={`${o.uri ?? o.name ?? "item"}-${i}`}
                className="flex flex-wrap items-baseline gap-x-2"
              >
                <span className="font-medium">
                  {o.name || o.uri || t("version.untitled")}
                </span>
                <span className="text-muted-foreground text-xs">
                  {otherItemType(o.type)}
                </span>
                {o.added_at && (
                  <span className="text-muted-foreground text-xs">
                    {t("version.addedOn", {
                      date: DateFormatter.dayMonthYear(new Date(o.added_at)),
                    })}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </Panel>
      )}

      <Panel bodyClassName="px-2 pt-4 sm:px-3">
        <Tabs key={versionId} defaultValue={defaultTab}>
          <TabsList className="mx-2">
            {!v.first && (
              <TabsTrigger value="changes">{t("version.changes")}</TabsTrigger>
            )}
            <TabsTrigger value="all">
              {t("version.allSongs", { n: formatNumber(data.tracks.length) })}
            </TabsTrigger>
          </TabsList>
          {!v.first && (
            <TabsContent value="changes" className="grid gap-6 pt-3">
              <section aria-label={t("version.added")} className="grid gap-2">
                <h3 className="px-2 text-sm font-semibold">
                  {t("version.added")}{" "}
                  <span className="text-good">
                    +{formatNumber(data.added.length)}
                  </span>
                </h3>
                {data.added.length === 0 ? (
                  <p className="text-muted-foreground px-2 text-sm">
                    {t("version.noAdded")}
                  </p>
                ) : (
                  <TrackRefList
                    label={t("version.addedLabel")}
                    mark="added"
                    rows={data.added.map((track) => ({ track }))}
                  />
                )}
              </section>
              <section aria-label={t("version.removed")} className="grid gap-2">
                <h3 className="px-2 text-sm font-semibold">
                  {t("version.removed")}{" "}
                  <span className="text-bad">
                    −{formatNumber(data.removed.length)}
                  </span>
                </h3>
                {data.removed.length === 0 ? (
                  <p className="text-muted-foreground px-2 text-sm">
                    {t("version.noRemoved")}
                  </p>
                ) : (
                  <TrackRefList
                    label={t("version.removedLabel")}
                    mark="removed"
                    rows={data.removed.map((track) => ({ track }))}
                  />
                )}
              </section>
            </TabsContent>
          )}
          <TabsContent value="all" className="pt-3">
            {data.tracks.length === 0 ? (
              <p className="text-muted-foreground px-2 text-sm">
                {t("version.empty")}
              </p>
            ) : (
              <TrackRefList
                label={t("version.allSongsLabel")}
                rows={data.tracks.map((t) => ({
                  track: t.track,
                  position: t.position + 1,
                  addedAt: t.addedAt,
                }))}
              />
            )}
          </TabsContent>
        </Tabs>
      </Panel>
    </div>
  );
}
