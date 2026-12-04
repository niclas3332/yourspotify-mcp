import { useState } from "react";
import { Timer } from "lucide-react";
import { api } from "@/api/endpoints";
import type { Session } from "@/api/types";
import { PlayCover } from "@/components/Cover";
import { ArtistLink, TrackLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { TrackOptions } from "@/components/TrackSelection";
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "@/components/ui/accordion";
import { useAlbums, useArtists } from "@/hooks/use-entities";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { DateFormatter } from "@/lib/date";
import { formatSpan } from "@/lib/format";
import { cn } from "@/lib/utils";

interface SessionView {
  key: string;
  start: Date;
  end: Date;
  plays: Session["distanceToLast"]["distance"][number]["info"][];
  tracks: Session["full_tracks"];
}

function toView(s: Session): SessionView | null {
  const plays = s.distanceToLast.distance.map((d) => d.info);
  const first = plays[0];
  const last = plays.at(-1);
  if (!first || !last) return null;
  return {
    key: plays.map((p) => p._id ?? p.played_at).join(","),
    start: new Date(first.played_at),
    end: new Date(new Date(last.played_at).getTime() + last.durationMs),
    plays,
    tracks: s.full_tracks ?? {},
  };
}

export default function Sessions() {
  const q = useIntervalQuery(["sessions"], (i) => api.sessions(i.start, i.end));
  const sessions = (q.data ?? [])
    .map(toView)
    .filter((s): s is SessionView => s !== null);

  const [open, setOpen] = useState<string[]>([]);
  // Covers and artist names only for opened sessions (keeps the id lists short).
  const opened = sessions.filter((s) => open.includes(s.key));
  const albumIds = opened
    .flatMap((s) => s.plays.map((p) => s.tracks[p.id]?.album ?? p.albumId))
    .filter(Boolean);
  const artistIds = opened
    .flatMap((s) => s.plays.map((p) => p.primaryArtistId))
    .filter(Boolean);
  const { albums } = useAlbums(albumIds);
  const { artists } = useArtists(artistIds);

  const longest = Math.max(
    1,
    ...sessions.map((s) => s.end.getTime() - s.start.getTime()),
  );

  return (
    <>
      <PageHeader
        title="Längste Sessions"
        subtitle="Deine fünf längsten Hör-Sessions. Eine Session endet, wenn zwischen zwei Songs mehr als 10 Minuten Pause liegen."
      />
      <Panel title="Top 5 Sessions">
        {q.isLoading ? (
          <Spinner
            className="py-8"
            label="Längste Sessions werden berechnet … das kann etwas dauern."
          />
        ) : q.error ? (
          <ErrorState error={q.error} retry={q.refetch} />
        ) : sessions.length === 0 ? (
          <EmptyState
            icon={<Timer className="size-6" />}
            title="Keine Sessions in diesem Zeitraum"
          >
            Für diesen Zeitraum gibt es keine Hör-Sessions. Wähle oben einen
            längeren Zeitraum.
          </EmptyState>
        ) : (
          <Accordion
            type="multiple"
            value={open}
            onValueChange={setOpen}
            className={cn("transition-opacity", q.stale && "opacity-50")}
          >
            {sessions.map((s, index) => {
              const length = s.end.getTime() - s.start.getTime();
              return (
                <AccordionItem key={s.key} value={s.key}>
                  <AccordionTrigger className="py-3.5">
                    <span className="grid min-w-0 flex-1 gap-2 sm:grid-cols-[2rem_minmax(0,14rem)_minmax(0,1fr)] sm:items-center sm:gap-4">
                      <span className="text-muted-foreground tabular hidden text-sm font-semibold sm:block">
                        {index + 1}
                      </span>
                      <span className="min-w-0">
                        <span className="block font-semibold">
                          {formatSpan(s.start, s.end)}
                        </span>
                        <span className="text-muted-foreground block text-sm">
                          {DateFormatter.listenedAt(s.start)}, {s.plays.length}{" "}
                          {s.plays.length === 1 ? "Song" : "Songs"}
                        </span>
                      </span>
                      <span
                        className="bg-muted block h-2 w-full overflow-hidden rounded-full"
                        aria-hidden
                      >
                        <span
                          className="bg-primary block h-full rounded-full"
                          style={{
                            width: `${Math.max(4, (length / longest) * 100)}%`,
                          }}
                        />
                      </span>
                    </span>
                  </AccordionTrigger>
                  <AccordionContent>
                    <ol className="grid gap-0.5">
                      {s.plays.map((p, i) => {
                        const track = s.tracks[p.id];
                        const album = albums[track?.album ?? p.albumId];
                        const artist = artists[p.primaryArtistId];
                        return (
                          <li
                            key={p._id ?? `${p.played_at}-${i}`}
                            className="group/row hover:bg-accent/60 grid grid-cols-[2rem_40px_minmax(0,1fr)_auto_2rem] items-center gap-3 rounded-lg px-2 py-1"
                          >
                            <span className="text-muted-foreground tabular text-right text-sm">
                              {i + 1}
                            </span>
                            <PlayCover
                              trackId={p.id}
                              trackName={track?.name}
                              images={album?.images}
                              size={40}
                            />
                            <span className="min-w-0">
                              {track ? (
                                <span className="block truncate text-sm font-medium">
                                  <TrackLink track={track} />
                                </span>
                              ) : (
                                <span className="text-muted-foreground block text-sm">
                                  Unbekannter Song
                                </span>
                              )}
                              <span className="text-muted-foreground block truncate text-sm">
                                {artist && <ArtistLink artist={artist} />}
                              </span>
                            </span>
                            <span className="text-muted-foreground tabular text-xs">
                              {DateFormatter.hour(new Date(p.played_at))}
                            </span>
                            {track ? (
                              <TrackOptions
                                track={track}
                                artistId={p.primaryArtistId}
                              />
                            ) : (
                              <span />
                            )}
                          </li>
                        );
                      })}
                    </ol>
                  </AccordionContent>
                </AccordionItem>
              );
            })}
          </Accordion>
        )}
      </Panel>
    </>
  );
}
