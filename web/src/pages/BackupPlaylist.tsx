import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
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
  readdBlockedReason,
} from "@/lib/backups";
import { DateFormatter, relativeTime } from "@/lib/date";
import { formatDuration, formatNumber, imageFromUrl } from "@/lib/format";
import { cn } from "@/lib/utils";

export default function BackupPlaylist() {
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
        title={data?.playlist.name ?? "Playlist-Backup"}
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
                Alle Backups
              </Link>
            </Button>
            {data?.playlist.url && !data.playlist.deleted && (
              <Button asChild variant="outline" size="sm">
                <a href={data.playlist.url} target="_blank" rel="noreferrer">
                  <ExternalLink className="mr-1.5 size-4" aria-hidden />
                  In Spotify öffnen
                </a>
              </Button>
            )}
          </div>
        }
      />

      {q.isLoading && (
        <Spinner className="py-6" label="Versionen werden geladen …" />
      )}
      {notFound && (
        <Panel>
          <EmptyState title="Keine Sicherung gefunden">
            Für diese Playlist gibt es noch keine gespeicherte Version. Starte
            unter „Playlist-Backups“ eine Sicherung.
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
              Diese Playlist wurde auf Spotify gelöscht. Die gesicherten
              Versionen bleiben erhalten; du kannst sie als neue Playlist
              wiederherstellen oder exportieren.
            </p>
          )}
          {data.versions.length === 0 ? (
            <Panel>
              <EmptyState title="Keine Versionen">
                {data.playlist.readable
                  ? "Die erste Version wird bei der nächsten Sicherung gespeichert."
                  : "Spotify gibt die Songs fremder Playlists nicht mehr heraus – nur Name und Bild."}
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
  return (
    <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
      {p.deleted && <Badge tone="bad">gelöscht</Badge>}
      <span>
        {[
          p.owner && !p.isLiked ? `von ${p.owner.name}` : null,
          `${formatNumber(p.trackCount)} Songs`,
          `${formatNumber(versions)} ${versions === 1 ? "Version" : "Versionen"}`,
          p.lastCheckedAt
            ? `zuletzt geprüft ${relativeTime(new Date(p.lastCheckedAt))}`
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
  return (
    <Panel
      title="Versionen"
      description="Neueste zuerst"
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
                    <Badge>erste Sicherung</Badge>
                  ) : onlyDetailsChanged(v) ? (
                    <Badge>Nur Details geändert</Badge>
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
                  {formatNumber(v.trackCount)} Songs · {relativeTime(taken)}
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
      toast.success(`Playlist „${res.playlist.name}“ angelegt`, {
        description: `${formatNumber(res.playlist.trackCount || (data?.version.trackCount ?? 0))} Songs, privat.`,
        duration: 15000,
        action: url
          ? {
              label: "In Spotify öffnen",
              onClick: () => window.open(url, "_blank", "noopener"),
            }
          : undefined,
      });
      void queryClient.invalidateQueries({ queryKey: ["playlists"] });
      void queryClient.invalidateQueries({ queryKey: ["backups"] });
    } catch (err) {
      toastActionError(
        err,
        "Die Playlist konnte nicht wiederhergestellt werden.",
      );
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
          ? "Alle entfernten Songs sind schon wieder drin."
          : `${res.added} ${res.added === 1 ? "Song" : "Songs"} ${playlist.isLiked ? "wieder geliked" : `wieder zu „${playlist.name}“ hinzugefügt`}`,
      );
      void queryClient.invalidateQueries({ queryKey: ["backups"] });
      void queryClient.invalidateQueries({ queryKey: ["backup", playlist.id] });
    } catch (err) {
      toastActionError(
        err,
        "Die Songs konnten nicht wieder hinzugefügt werden.",
      );
    } finally {
      setBusy(null);
    }
  };

  if (q.isLoading)
    return <Spinner className="py-6" label="Version wird geladen …" />;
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
        title={`Version vom ${DateFormatter.dateTime(new Date(v.takenAt))}`}
        description={
          <>
            „{v.name}“ · {formatNumber(v.trackCount)} Songs ·{" "}
            {formatDuration(v.durationMs)}
            {!v.first &&
              (onlyDetailsChanged(v) ? (
                <> · keine Songs geändert, nur Details</>
              ) : (
                <>
                  {" "}
                  · {formatNumber(v.added)} dazu, {formatNumber(v.removed)}{" "}
                  entfernt ggü. der Version davor
                </>
              ))}
            {changes.length > 0 && (
              <span className="block">Außerdem: {changes.join(" · ")}</span>
            )}
            {v.meta?.description && (
              <span className="block italic">„{v.meta.description}“</span>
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
            Als neue Playlist wiederherstellen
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
            {playlist.isLiked
              ? "Entfernte Songs wieder liken"
              : "Entfernte Songs wieder hinzufügen"}
            {data.removed.length > 0 &&
              ` (${formatNumber(data.removed.length)})`}
          </Button>
          <a
            href={exportUrl("csv")}
            download
            className={buttonVariants({ variant: "ghost", size: "sm" })}
          >
            <Download className="mr-1.5 size-4" aria-hidden />
            Export CSV
          </a>
          <a
            href={exportUrl("json")}
            download
            className={buttonVariants({ variant: "ghost", size: "sm" })}
          >
            <Download className="mr-1.5 size-4" aria-hidden />
            Export JSON
          </a>
        </div>
        {readdHint && data.removed.length > 0 && (
          <p className="text-muted-foreground mt-2 text-xs">{readdHint}</p>
        )}
        <p className="text-muted-foreground mt-2 text-xs">
          „Als neue Playlist“ legt eine private Playlist mit genau den Songs
          dieser Version an.
        </p>
      </Panel>

      {otherItems.length > 0 && (
        <Panel
          title="Weitere Einträge"
          description="Einträge, die keine normalen Songs sind (lokale Dateien, Podcast-Folgen). Sie lassen sich nicht wiederherstellen."
        >
          <ul className="grid gap-1.5 text-sm">
            {otherItems.map((o, i) => (
              <li
                key={`${o.uri ?? o.name ?? "item"}-${i}`}
                className="flex flex-wrap items-baseline gap-x-2"
              >
                <span className="font-medium">
                  {o.name || o.uri || "Ohne Namen"}
                </span>
                <span className="text-muted-foreground text-xs">
                  {otherItemType(o.type)}
                </span>
                {o.added_at && (
                  <span className="text-muted-foreground text-xs">
                    hinzugefügt{" "}
                    {DateFormatter.dayMonthYear(new Date(o.added_at))}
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
            {!v.first && <TabsTrigger value="changes">Änderungen</TabsTrigger>}
            <TabsTrigger value="all">
              Alle Songs ({formatNumber(data.tracks.length)})
            </TabsTrigger>
          </TabsList>
          {!v.first && (
            <TabsContent value="changes" className="grid gap-6 pt-3">
              <section aria-label="Hinzugefügt" className="grid gap-2">
                <h3 className="px-2 text-sm font-semibold">
                  Hinzugefügt{" "}
                  <span className="text-good">
                    +{formatNumber(data.added.length)}
                  </span>
                </h3>
                {data.added.length === 0 ? (
                  <p className="text-muted-foreground px-2 text-sm">
                    Keine neuen Songs.
                  </p>
                ) : (
                  <TrackRefList
                    label="Hinzugefügte Songs"
                    mark="added"
                    rows={data.added.map((track) => ({ track }))}
                  />
                )}
              </section>
              <section aria-label="Entfernt" className="grid gap-2">
                <h3 className="px-2 text-sm font-semibold">
                  Entfernt{" "}
                  <span className="text-bad">
                    −{formatNumber(data.removed.length)}
                  </span>
                </h3>
                {data.removed.length === 0 ? (
                  <p className="text-muted-foreground px-2 text-sm">
                    Keine Songs entfernt.
                  </p>
                ) : (
                  <TrackRefList
                    label="Entfernte Songs"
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
                Diese Version ist leer.
              </p>
            ) : (
              <TrackRefList
                label="Alle Songs dieser Version"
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
