import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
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
      toast.success("Sicherung abgeschlossen");
      void queryClient.invalidateQueries({ queryKey: ["backup"] });
    }
    wasRunning.current = data.running;
  }, [data, queryClient]);

  const run = async () => {
    setStarting(true);
    try {
      const res = await api.runBackup();
      if (res?.code === "BACKUP_RUNNING")
        toast.info("Eine Sicherung läuft bereits.");
      else
        toast.success("Sicherung gestartet", {
          description: "Alle Playlists werden geprüft, geänderte gesichert.",
        });
      // Start polling at once; the server answer confirms or ends it.
      queryClient.setQueryData(["backups"], (old: typeof data) =>
        old ? { ...old, running: true } : old,
      );
      void q.refetch();
    } catch (err) {
      toastActionError(err, "Die Sicherung konnte nicht gestartet werden.");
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
        title="Playlist-Backups"
        subtitle="Alle paar Stunden sichert der Server deine Playlists und Lieblingssongs. Jede Änderung wird eine neue Version."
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
            {data?.running ? "Sicherung läuft …" : "Jetzt sichern"}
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
                Sicherung läuft, die Liste aktualisiert sich alle 2 Sekunden.
              </span>
            )}
            {data.lastRunAt ? (
              <When label="Letzte Sicherung" iso={data.lastRunAt} />
            ) : (
              <span>Noch keine Sicherung gelaufen.</span>
            )}
            {!data.running && (
              <When label="Nächste Sicherung" iso={data.nextRunAt} />
            )}
          </p>
        )}

        {data && data.missingScopes.length > 0 && (
          <SpotifyReconnect missingScopes={data.missingScopes} />
        )}
        {q.isLoading && (
          <Spinner className="py-6" label="Sicherungen werden geladen …" />
        )}
        {q.error &&
          !data &&
          (needsSpotifyReconnect(q.error) ? (
            <SpotifyReconnect error={q.error} />
          ) : (
            <ErrorState error={q.error} retry={() => void q.refetch()} />
          ))}

        {data && playlists.length === 0 && (
          <Panel>
            <EmptyState title="Noch keine Sicherung">
              Starte die erste Sicherung mit „Jetzt sichern“. Danach prüft der
              Server deine Playlists automatisch.
            </EmptyState>
          </Panel>
        )}

        {liked.length > 0 && <Group title="Lieblingssongs" items={liked} />}
        {readable.length > 0 && (
          <Group title="Eigene und gemeinsame Playlists" items={readable} />
        )}
        {followed.length > 0 && (
          <Group
            title="Gefolgte Playlists"
            description="Spotify gibt die Songs fremder Playlists nicht mehr heraus – nur Name und Bild. Diese Playlists lassen sich deshalb nicht sichern."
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
  const openable = p.versions > 0;
  const content = (
    <>
      <Cover images={imageFromUrl(p.image)} size={48} />
      <div className="min-w-0 flex-1">
        <p className="flex min-w-0 items-center gap-2">
          <span className="truncate font-medium">{p.name}</span>
          {p.deleted && <Badge tone="bad">gelöscht</Badge>}
          {!p.readable && <Badge>nur Name und Bild</Badge>}
        </p>
        <p className="text-muted-foreground truncate text-sm">
          {[
            p.owner && !p.isLiked ? `von ${p.owner.name}` : null,
            `${formatNumber(p.trackCount)} ${p.trackCount === 1 ? "Song" : "Songs"}`,
            `${formatNumber(p.versions)} ${p.versions === 1 ? "Version" : "Versionen"}`,
            p.lastChangedAt
              ? `zuletzt geändert ${relativeTime(new Date(p.lastChangedAt))}`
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
