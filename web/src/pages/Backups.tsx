import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { ChevronRight, DatabaseBackup, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { BackupPlaylist } from "@/api/types";
import { Badge } from "@/components/backups/Badge";
import { Cover } from "@/components/Cover";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { SpotifyReconnect } from "@/components/SpotifyReconnect";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { Button } from "@/components/ui/button";
import { toastActionError } from "@/lib/action-errors";
import { needsSpotifyReconnect } from "@/lib/auth";
import { DateFormatter, relativeTime } from "@/lib/date";
import { formatNumber, imageFromUrl } from "@/lib/format";
import { cn } from "@/lib/utils";
import { playlistName } from "@/lib/backups";

function When({ label, iso }: { label: string; iso: string | null }) {
  if (!iso) return null;
  const d = new Date(iso);
  return (
    <span>
      {label}{" "}
      <time
        dateTime={iso}
        title={DateFormatter.dateTime(d)}
        className="text-foreground font-medium"
      >
        {relativeTime(d)}
      </time>
    </span>
  );
}

export default function Backups() {
  const { t } = useTranslation("backups");
  const queryClient = useQueryClient();
  const q = useQuery({
    queryKey: ["backups"],
    queryFn: api.backups,
    refetchInterval: (query) => (query.state.data?.running ? 2000 : false),
  });
  const [starting, setStarting] = useState(false);
  const data = q.data;

  // Running → done: tell the user and reload the playlist pages.
  const wasRunning = useRef(false);
  useEffect(() => {
    if (!data) return;
    if (wasRunning.current && !data.running) {
      toast.success(t("list.toast.done"));
      void queryClient.invalidateQueries({ queryKey: ["backup"] });
    }
    wasRunning.current = data.running;
  }, [data, queryClient, t]);

  const run = async () => {
    setStarting(true);
    try {
      const res = await api.runBackup();
      if (res?.code === "BACKUP_RUNNING")
        toast.info(t("list.toast.alreadyRunning"));
      else
        toast.success(t("list.toast.started"), {
          description: t("list.toast.startedDescription"),
        });
      // Start polling at once; the server answer confirms or ends it.
      queryClient.setQueryData(["backups"], (old: typeof data) =>
        old ? { ...old, running: true } : old,
      );
      void q.refetch();
    } catch (err) {
      toastActionError(err, t("list.toast.startError"));
    } finally {
      setStarting(false);
    }
  };

  const playlists = data?.playlists ?? [];
  const liked = playlists.filter((p) => p.isLiked);
  const readable = playlists.filter((p) => !p.isLiked && p.readable);
  const followed = playlists.filter((p) => !p.isLiked && !p.readable);

  return (
    <>
      <PageHeader
        title={t("list.title")}
        subtitle={t("list.subtitle")}
        showInterval={false}
        actions={
          <Button
            onClick={() => void run()}
            disabled={starting || data?.running}
          >
            {starting || data?.running ? (
              <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
            ) : (
              <DatabaseBackup className="mr-2 size-4" aria-hidden />
            )}
            {data?.running ? t("list.running") : t("list.run")}
          </Button>
        }
      />

      <div className="grid gap-6">
        {data && (
          <p
            className="text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-sm"
            aria-live="polite"
          >
            {data.running && (
              <span className="text-foreground inline-flex items-center gap-1.5 font-medium">
                <Loader2 className="size-4 animate-spin" aria-hidden />{" "}
                {t("list.runningHint")}
              </span>
            )}
            {data.lastRunAt ? (
              <When label={t("list.lastRun")} iso={data.lastRunAt} />
            ) : (
              <span>{t("list.noRunYet")}</span>
            )}
            {!data.running && (
              <When label={t("list.nextRun")} iso={data.nextRunAt} />
            )}
          </p>
        )}

        {data && data.missingScopes.length > 0 && (
          <SpotifyReconnect missingScopes={data.missingScopes} />
        )}
        {q.isLoading && <Spinner className="py-6" label={t("list.loading")} />}
        {q.error &&
          !data &&
          (needsSpotifyReconnect(q.error) ? (
            <SpotifyReconnect error={q.error} />
          ) : (
            <ErrorState error={q.error} retry={() => void q.refetch()} />
          ))}

        {data && playlists.length === 0 && (
          <Panel>
            <EmptyState title={t("list.emptyTitle")}>
              {t("list.emptyText")}
            </EmptyState>
          </Panel>
        )}

        {liked.length > 0 && <Group title={t("list.liked")} items={liked} />}
        {readable.length > 0 && (
          <Group title={t("list.readable")} items={readable} />
        )}
        {followed.length > 0 && (
          <Group
            title={t("list.followed")}
            description={t("list.followedDescription")}
            items={followed}
          />
        )}
      </div>
    </>
  );
}

function Group({
  title,
  description,
  items,
}: {
  title: string;
  description?: string;
  items: BackupPlaylist[];
}) {
  return (
    <Panel title={title} description={description} bodyClassName="px-2 sm:px-3">
      <ul className="grid grid-cols-[minmax(0,1fr)]">
        {items.map((p) => (
          <li key={p.id}>
            <PlaylistRow playlist={p} />
          </li>
        ))}
      </ul>
    </Panel>
  );
}

function PlaylistRow({ playlist: p }: { playlist: BackupPlaylist }) {
  const { t } = useTranslation("backups");
  const openable = p.versions > 0;
  const content = (
    <>
      <Cover images={imageFromUrl(p.image)} size={48} />
      <div className="min-w-0 flex-1">
        <p className="flex min-w-0 items-center gap-2">
          <span className="truncate font-medium">{playlistName(p)}</span>
          {p.deleted && <Badge tone="bad">{t("list.deleted")}</Badge>}
          {!p.readable && <Badge>{t("list.onlyNameImage")}</Badge>}
        </p>
        <p className="text-muted-foreground truncate text-sm">
          {[
            p.owner && !p.isLiked
              ? t("list.owner", { name: p.owner.name })
              : null,
            t("list.songs", {
              count: p.trackCount,
              n: formatNumber(p.trackCount),
            }),
            t("list.versions", {
              count: p.versions,
              n: formatNumber(p.versions),
            }),
            p.lastChangedAt
              ? t("list.lastChanged", {
                  time: relativeTime(new Date(p.lastChangedAt)),
                })
              : null,
          ]
            .filter(Boolean)
            .join(" · ")}
        </p>
      </div>
      {openable && (
        <ChevronRight
          className="text-muted-foreground size-4 shrink-0"
          aria-hidden
        />
      )}
    </>
  );
  const cls = "flex items-center gap-3 rounded-lg px-2 py-2";
  if (!openable) return <div className={cn(cls, "opacity-80")}>{content}</div>;
  return (
    <Link
      to={`/backups/${encodeURIComponent(p.id)}`}
      className={cn(cls, "hover:bg-accent/60 transition-colors")}
    >
      {content}
    </Link>
  );
}
