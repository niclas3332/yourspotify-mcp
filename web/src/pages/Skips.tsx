import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { Loader2 } from "lucide-react";
import { api } from "@/api/endpoints";
import { Panel } from "@/components/Panel";
import { PageHeader } from "@/components/PageHeader";
import {
  EstimatedTable,
  HistoryTable,
  MeasuredTable,
} from "@/components/skips/SkipTables";
import { SKIPS_PAGE } from "@/components/skips/skips-format";
import { StatTile } from "@/components/StatTile";
import { EmptyState, ErrorState } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useApp } from "@/context/app-context";
import { spotifyLoginUrl } from "@/lib/auth";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { intervalKey } from "@/lib/intervals";
import {
  coversIntervalPartially,
  formatRate,
  measuredState,
  overallRate,
  trackedSinceLabel,
} from "@/lib/skips";
import { cn } from "@/lib/utils";

const PLAYBACK_SCOPE = "user-read-playback-state";

function TableSkeleton() {
  return (
    <div className="grid gap-3" aria-hidden>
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
  );
}

function MoreButton({
  onClick,
  loading,
}: {
  onClick: () => void;
  loading: boolean;
}) {
  return (
    <div className="mt-4 flex justify-center">
      <Button variant="outline" onClick={onClick} disabled={loading}>
        {loading && (
          <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
        )}
        Mehr laden
      </Button>
    </div>
  );
}

export default function Skips() {
  const { user, guest, interval } = useApp();
  // Both lists come in one response and share nb/offset; the server allows nb ≤ 100,
  // so more rows are loaded as further pages (offset) and appended per list.
  const q = useInfiniteQuery({
    queryKey: ["skips", intervalKey(interval)],
    queryFn: ({ pageParam }) =>
      api.skips(interval.start, interval.end, SKIPS_PAGE, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.songs.length >= SKIPS_PAGE ||
      last.estimated.length >= SKIPS_PAGE ||
      (last.history?.length ?? 0) >= SKIPS_PAGE
        ? pages.length * SKIPS_PAGE
        : undefined,
    placeholderData: keepPreviousData,
  });
  const pages = q.data?.pages ?? [];
  const first = pages[0];
  const lastPage = pages[pages.length - 1];
  const data = first && {
    ...first,
    songs: pages.flatMap((p) => p.songs),
    estimated: pages.flatMap((p) => p.estimated),
    history: pages.flatMap((p) => p.history ?? []),
  };
  const moreSongs = !!lastPage && lastPage.songs.length >= SKIPS_PAGE;
  const moreEstimated = !!lastPage && lastPage.estimated.length >= SKIPS_PAGE;
  const moreHistory =
    !!lastPage && (lastPage.history?.length ?? 0) >= SKIPS_PAGE;
  const historyRange = data?.historyRange ?? null;
  const historyTotals = data?.historyTotals ?? null;
  const loadMore = () => void q.fetchNextPage();
  const loadingMore = q.isFetchingNextPage;
  const stale = q.isPlaceholderData;

  const trackingEnabled = user?.settings.skipTracking !== false;
  const missingScope = (user?.missingScopes ?? []).includes(PLAYBACK_SCOPE);
  const state = data ? measuredState(data, trackingEnabled) : null;
  const since = data ? trackedSinceLabel(data.trackedSince) : null;
  const partial = data
    ? coversIntervalPartially(data.trackedSince, interval.start)
    : false;

  return (
    <>
      <PageHeader
        title="Skips"
        subtitle="Welche Songs du überspringst und welche du bis zum Ende hörst."
      />

      {q.error && !data && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}

      <div
        className={cn("grid gap-6 transition-opacity", stale && "opacity-60")}
      >
        <section aria-labelledby="skips-measured" className="grid gap-4">
          <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
            <h2 id="skips-measured" className="display text-xl font-semibold">
              Gemessene Skips
            </h2>
            {since && (
              <p className="text-muted-foreground text-sm">
                Skip-Tracker misst {since}
              </p>
            )}
          </div>

          {(q.isLoading || state === "data") && (
            <div className="grid gap-4 sm:grid-cols-3">
              <StatTile
                label="Wiedergaben erfasst"
                loading={q.isLoading}
                value={data && formatNumber(data.totals.events)}
              />
              <StatTile
                label="Davon übersprungen"
                loading={q.isLoading}
                value={data && formatNumber(data.totals.skips)}
              />
              <StatTile
                label="Skip-Quote"
                loading={q.isLoading}
                value={data && formatRate(overallRate(data.totals))}
              />
            </div>
          )}

          {state === "data" && partial && data?.trackedSince && (
            <p className="bg-signal-soft text-signal rounded-lg px-4 py-2.5 text-sm">
              Der Skip-Tracker läuft erst seit{" "}
              {DateFormatter.longDate(new Date(data.trackedSince))}. Für die
              Zeit davor im gewählten Zeitraum gibt es keine Messwerte.
            </p>
          )}

          <Panel
            title="Songs nach Skips"
            description={
              state === "data"
                ? "Gezählt, wenn du einen Song vor dem Ende weiterschaltest. Unter dem Song steht „übersprungen/Wiedergaben“ je Quelle."
                : undefined
            }
          >
            {q.isLoading && <TableSkeleton />}

            {state === "disabled" && (
              <EmptyState
                title="Der Skip-Tracker ist ausgeschaltet"
                action={
                  !guest && (
                    <Button asChild variant="outline">
                      <Link to="/settings/statistics">
                        Zu den Einstellungen
                      </Link>
                    </Button>
                  )
                }
              >
                Schalte ihn in den Einstellungen unter Statistik ein. Ab dann
                misst der Server, welche Songs du vor dem Ende weiterschaltest.
                Bis dahin siehst du unten nur die Schätzung aus dem Verlauf.
              </EmptyState>
            )}

            {state === "waiting" && (
              <EmptyState
                title="Noch keine Messwerte"
                action={
                  !guest &&
                  missingScope && (
                    <Button
                      onClick={() =>
                        window.location.assign(spotifyLoginUrl("/skips"))
                      }
                    >
                      Spotify neu verbinden
                    </Button>
                  )
                }
              >
                Der Skip-Tracker zeichnet ab jetzt auf, solange du Spotify
                hörst. Dafür braucht er die Spotify-Berechtigung „
                {PLAYBACK_SCOPE}“.
                {missingScope &&
                  " Diese Berechtigung fehlt noch. Verbinde Spotify neu, damit gemessen werden kann."}
              </EmptyState>
            )}

            {state === "empty" && (
              <EmptyState title="Keine Wiedergaben in diesem Zeitraum">
                Der Skip-Tracker hat im gewählten Zeitraum nichts erfasst. Wähle
                oben einen anderen Zeitraum.
              </EmptyState>
            )}

            {state === "data" && data && (
              <>
                {data.songs.length > 0 ? (
                  <MeasuredTable songs={data.songs} />
                ) : (
                  <EmptyState title="Keine Songs übersprungen">
                    Im gewählten Zeitraum hast du jeden Song zu Ende gehört.
                  </EmptyState>
                )}
                {moreSongs && (
                  <MoreButton onClick={loadMore} loading={loadingMore} />
                )}
              </>
            )}
          </Panel>
        </section>

        <section aria-labelledby="skips-history" className="grid gap-4">
          <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
            <h2 id="skips-history" className="display text-xl font-semibold">
              Aus dem Datenexport
            </h2>
            {historyRange && (
              <p className="text-muted-foreground text-sm">
                Export vom{" "}
                {DateFormatter.longDate(new Date(historyRange.first))} bis{" "}
                {DateFormatter.longDate(new Date(historyRange.last))}
              </p>
            )}
          </div>

          {data && !historyRange && (
            <Panel>
              <EmptyState title="Kein Datenexport importiert">
                Diesen Bereich füllt der Import des erweiterten
                Streaming-Verlaufs („Extended streaming history“) von Spotify.
                Er enthält auch Wiedergaben unter 30 Sekunden und zeigt, ob du
                einen Song bewusst gestartet hast oder ob er beim Runterhören
                lief.
              </EmptyState>
            </Panel>
          )}

          {historyRange && historyTotals && (
            <div className="grid gap-4 sm:grid-cols-3">
              <StatTile
                label="Einträge im Zeitraum"
                value={formatNumber(historyTotals.entries)}
                secondary={`davon ${formatNumber(historyTotals.skips)} übersprungen`}
              />
              <StatTile
                label="Bewusst gestartet"
                value={formatNumber(historyTotals.chosen)}
                secondary={`davon ${formatNumber(historyTotals.chosenSkips)} übersprungen`}
              />
              <StatTile
                label="Beim Runterhören"
                value={formatNumber(historyTotals.passive)}
                secondary={`davon ${formatNumber(historyTotals.passiveSkips)} übersprungen`}
              />
            </div>
          )}

          {historyRange && data && (
            <Panel
              title="Songs nach Skips im Datenexport"
              description="Auch Wiedergaben unter 30 Sekunden. „Bewusst gestartet“: du hast den Song angeklickt. „Beim Runterhören“: er lief automatisch als nächster Song."
            >
              {data.history.length === 0 ? (
                <EmptyState title="Keine Skips im Datenexport">
                  Im gewählten Zeitraum enthält der Export keine Skips.
                </EmptyState>
              ) : (
                <>
                  <HistoryTable items={data.history} />
                  {moreHistory && (
                    <MoreButton onClick={loadMore} loading={loadingMore} />
                  )}
                </>
              )}
            </Panel>
          )}
        </section>

        <section aria-labelledby="skips-estimated" className="grid gap-4">
          <h2 id="skips-estimated" className="display text-xl font-semibold">
            Geschätzt aus dem Verlauf
          </h2>
          <Panel
            title="Früh beendete Songs"
            description={
              <>
                Geschätzt aus den Abständen im Verlauf: Startet der nächste Song
                deutlich vor dem Ende dieses Songs, zählt er als früh beendet.
                Spotify speichert Wiedergaben unter 30 Sekunden gar nicht,
                schnelle Skips fehlen hier also.
              </>
            }
          >
            {q.isLoading && <TableSkeleton />}
            {data && data.estimated.length === 0 && (
              <EmptyState title="Keine früh beendeten Songs">
                Im gewählten Zeitraum gibt es keine Songs, die laut Verlauf vor
                dem Ende abgebrochen wurden.
              </EmptyState>
            )}
            {data && data.estimated.length > 0 && (
              <>
                <EstimatedTable items={data.estimated} />
                {moreEstimated && (
                  <MoreButton onClick={loadMore} loading={loadingMore} />
                )}
              </>
            )}
          </Panel>
        </section>
      </div>
    </>
  );
}
