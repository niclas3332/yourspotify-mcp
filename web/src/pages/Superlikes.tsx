import { useState } from "react";
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { Heart, Undo2 } from "lucide-react";
import { api } from "@/api/endpoints";
import type { SuperlikeItem } from "@/api/types";
import { PlayCover } from "@/components/Cover";
import { ArtistLinks, TrackLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { Button } from "@/components/ui/button";
import { toastActionError } from "@/lib/action-errors";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";

const PERIODS = [
  { key: "last30", label: "30 Tage", days: 30 },
  { key: "last365", label: "12 Monate", days: 365 },
  { key: "all", label: "Gesamt", days: 0 },
] as const;
type PeriodKey = (typeof PERIODS)[number]["key"];

/** Ranking of the local superlikes, or the songs of one context. */
export default function Superlikes() {
  const [period, setPeriod] = useState<PeriodKey>("all");
  const [context, setContext] = useState<string | null>(null);

  const contexts = useQuery({
    queryKey: ["contexts"],
    queryFn: () => api.contexts(),
  });
  const ranking = useQuery({
    queryKey: ["superlikes", period],
    queryFn: () => {
      const days = PERIODS.find((p) => p.key === period)?.days ?? 0;
      const end = new Date();
      const start = days
        ? new Date(end.getTime() - days * 86_400_000)
        : new Date(0);
      return api.superlikes(start, end, 100);
    },
    enabled: context === null,
    placeholderData: keepPreviousData,
  });
  const byContext = useQuery({
    queryKey: ["context-tracks", context],
    queryFn: () => api.contextTracks(context!),
    enabled: context !== null,
  });

  const active = context === null ? ranking : byContext;
  const items = active.data ?? [];

  return (
    <>
      <PageHeader
        title="Superlikes"
        subtitle="Deine Mehrfach-Likes und Kontexte. Nur in dieser App gespeichert, Spotify bleibt unverändert."
      />

      <div className="mb-5 flex flex-wrap items-center gap-2">
        <span className="text-muted-foreground mr-1 text-sm">Kontext:</span>
        <Button
          size="sm"
          variant={context === null ? "default" : "outline"}
          onClick={() => setContext(null)}
        >
          Alle Superlikes
        </Button>
        {(contexts.data ?? []).map((c) => (
          <Button
            key={c.id}
            size="sm"
            variant={context === c.name ? "default" : "outline"}
            onClick={() => setContext(c.name)}
          >
            {c.name}
            <span className="tabular opacity-70">{c.count}</span>
          </Button>
        ))}
      </div>

      <Panel
        title={context ?? "Rangliste"}
        actions={
          context === null && (
            <div className="flex gap-1">
              {PERIODS.map((p) => (
                <Button
                  key={p.key}
                  size="sm"
                  variant={period === p.key ? "secondary" : "ghost"}
                  onClick={() => setPeriod(p.key)}
                >
                  {p.label}
                </Button>
              ))}
            </div>
          )
        }
      >
        {active.isLoading ? (
          <Spinner className="py-10" />
        ) : active.error ? (
          <ErrorState
            error={active.error}
            retry={() => void active.refetch()}
          />
        ) : items.length === 0 ? (
          <EmptyState
            icon={<Heart className="size-6" />}
            title="Noch nichts da"
          >
            {context === null
              ? "Gib einem Song auf seiner Songseite oder per MCP einen Superlike."
              : "Diesem Kontext ist kein Song zugeordnet."}
          </EmptyState>
        ) : (
          <SongList items={items} showCount={context === null} />
        )}
      </Panel>
    </>
  );
}

/** Readable name of a superlike source ("" = saved before sources existed). */
function sourceLabel(source: string): string {
  return source || "Unbekannt";
}

function SongList({
  items,
  showCount,
}: {
  items: SuperlikeItem[];
  showCount: boolean;
}) {
  const qc = useQueryClient();
  const ids = items.map((i) => i.track_id);
  const tracks = useQuery({
    queryKey: ["tracks", ids],
    queryFn: () => api.tracks(ids),
    staleTime: 10 * 60_000,
  });
  const albumIds = [
    ...new Set(tracks.data?.map((t) => t.album).filter(Boolean) ?? []),
  ].sort();
  const albums = useQuery({
    queryKey: ["albums", albumIds],
    queryFn: () => api.albums(albumIds),
    enabled: albumIds.length > 0,
    staleTime: 10 * 60_000,
  });
  const artistIds = [
    ...new Set(tracks.data?.flatMap((t) => t.artists) ?? []),
  ].sort();
  const artists = useQuery({
    queryKey: ["artists", artistIds],
    queryFn: () => api.artists(artistIds),
    enabled: artistIds.length > 0,
    staleTime: 10 * 60_000,
  });
  const undo = useMutation({
    mutationFn: (id: string) => api.removeSuperlike(id),
    onSuccess: (_, id) => {
      void qc.invalidateQueries({ queryKey: ["superlikes"] });
      void qc.invalidateQueries({ queryKey: ["track-local", id] });
    },
    onError: (e) => toastActionError(e, "Zurücknehmen fehlgeschlagen."),
  });

  return (
    <ol className="grid gap-1">
      {items.map((it, i) => {
        const t = tracks.data?.find((x) => x.id === it.track_id);
        const al = albums.data?.find((x) => x.id === t?.album);
        const as = (t?.artists ?? [])
          .map((a) => artists.data?.find((x) => x.id === a))
          .filter((a) => a !== undefined);
        const name = it.name || t?.name || it.track_id;
        const date = new Date(it.last_liked_at);
        const sources = it.sources ?? [];
        return (
          <li
            key={it.track_id}
            className="flex items-center gap-3 border-b py-2 text-sm last:border-b-0"
          >
            <span className="text-muted-foreground tabular w-6 text-right">
              {i + 1}
            </span>
            <PlayCover
              trackId={it.track_id}
              trackName={name}
              images={al?.images}
              size={44}
            />
            <div className="min-w-0 flex-1">
              <span className="block truncate font-medium">
                <TrackLink track={{ id: it.track_id, name }} />
              </span>
              {as.length > 0 && (
                <span className="text-muted-foreground block truncate text-xs">
                  <ArtistLinks artists={as} />
                </span>
              )}
              {showCount && sources.length > 0 && (
                <span className="text-muted-foreground block truncate text-xs">
                  via{" "}
                  {sources
                    .map((s) =>
                      sources.length > 1 || s.count > 1
                        ? `${sourceLabel(s.source)} ×${s.count}`
                        : sourceLabel(s.source),
                    )
                    .join(", ")}
                </span>
              )}
            </div>
            <time
              dateTime={date.toISOString()}
              className="text-muted-foreground tabular hidden text-xs sm:block"
              title={showCount ? "Letzter Superlike" : "Zugeordnet am"}
            >
              {DateFormatter.dateTime(date)}
            </time>
            {showCount && (
              <>
                <span className="tabular flex w-12 items-center justify-end gap-1 font-semibold">
                  <Heart className="text-primary size-3.5" />
                  {formatNumber(it.count)}
                </span>
                <Button
                  size="icon"
                  variant="ghost"
                  className="size-8"
                  title="Neuesten Superlike zurücknehmen"
                  aria-label={`Neuesten Superlike von ${name} zurücknehmen`}
                  disabled={undo.isPending && undo.variables === it.track_id}
                  onClick={() => undo.mutate(it.track_id)}
                >
                  <Undo2 className="size-4" />
                </Button>
              </>
            )}
          </li>
        );
      })}
    </ol>
  );
}
