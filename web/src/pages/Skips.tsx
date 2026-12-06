import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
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
  const { t } = useTranslation("skips");
  return (
    <div className="mt-4 flex justify-center">
      <Button variant="outline" onClick={onClick} disabled={loading}>
        {loading && (
          <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
        )}
        {t("loadMore")}
      </Button>
    </div>
  );
}

export default function Skips() {
  const { t } = useTranslation("skips");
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
      <PageHeader title={t("title")} subtitle={t("subtitle")} />

      {q.error && !data && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}

      <div
        className={cn("grid gap-6 transition-opacity", stale && "opacity-60")}
      >
        <section aria-labelledby="skips-measured" className="grid gap-4">
          <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
            <h2 id="skips-measured" className="display text-xl font-semibold">
              {t("measured.heading")}
            </h2>
            {since && (
              <p className="text-muted-foreground text-sm">
                {t("measured.since", { since })}
              </p>
            )}
          </div>

          {(q.isLoading || state === "data") && (
            <div className="grid gap-4 sm:grid-cols-3">
              <StatTile
                label={t("measured.events")}
                loading={q.isLoading}
                value={data && formatNumber(data.totals.events)}
              />
              <StatTile
                label={t("measured.skipped")}
                loading={q.isLoading}
                value={data && formatNumber(data.totals.skips)}
              />
              <StatTile
                label={t("measured.rate")}
                loading={q.isLoading}
                value={data && formatRate(overallRate(data.totals))}
              />
            </div>
          )}

          {state === "data" && partial && data?.trackedSince && (
            <p className="bg-signal-soft text-signal rounded-lg px-4 py-2.5 text-sm">
              {t("measured.partial", {
                date: DateFormatter.longDate(new Date(data.trackedSince)),
              })}
            </p>
          )}

          <Panel
            title={t("measured.panelTitle")}
            description={
              state === "data" ? t("measured.panelDescription") : undefined
            }
          >
            {q.isLoading && <TableSkeleton />}

            {state === "disabled" && (
              <EmptyState
                title={t("disabled.title")}
                action={
                  !guest && (
                    <Button asChild variant="outline">
                      <Link to="/settings/statistics">
                        {t("disabled.toSettings")}
                      </Link>
                    </Button>
                  )
                }
              >
                {t("disabled.text")}
              </EmptyState>
            )}

            {state === "waiting" && (
              <EmptyState
                title={t("waiting.title")}
                action={
                  !guest &&
                  missingScope && (
                    <Button
                      onClick={() =>
                        window.location.assign(spotifyLoginUrl("/skips"))
                      }
                    >
                      {t("waiting.reconnect")}
                    </Button>
                  )
                }
              >
                {t("waiting.text", { scope: PLAYBACK_SCOPE })}
                {missingScope && ` ${t("waiting.missingScope")}`}
              </EmptyState>
            )}

            {state === "empty" && (
              <EmptyState title={t("empty.title")}>
                {t("empty.text")}
              </EmptyState>
            )}

            {state === "data" && data && (
              <>
                {data.songs.length > 0 ? (
                  <MeasuredTable songs={data.songs} />
                ) : (
                  <EmptyState title={t("noSkips.title")}>
                    {t("noSkips.text")}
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
              {t("history.heading")}
            </h2>
            {historyRange && (
              <p className="text-muted-foreground text-sm">
                {t("history.range", {
                  first: DateFormatter.longDate(new Date(historyRange.first)),
                  last: DateFormatter.longDate(new Date(historyRange.last)),
                })}
              </p>
            )}
          </div>

          {data && !historyRange && (
            <Panel>
              <EmptyState title={t("history.noImport.title")}>
                {t("history.noImport.text")}
              </EmptyState>
            </Panel>
          )}

          {historyRange && historyTotals && (
            <div className="grid gap-4 sm:grid-cols-3">
              <StatTile
                label={t("history.entries")}
                value={formatNumber(historyTotals.entries)}
                secondary={t("history.ofWhichSkipped", {
                  n: formatNumber(historyTotals.skips),
                })}
              />
              <StatTile
                label={t("history.chosen")}
                value={formatNumber(historyTotals.chosen)}
                secondary={t("history.ofWhichSkipped", {
                  n: formatNumber(historyTotals.chosenSkips),
                })}
              />
              <StatTile
                label={t("history.passive")}
                value={formatNumber(historyTotals.passive)}
                secondary={t("history.ofWhichSkipped", {
                  n: formatNumber(historyTotals.passiveSkips),
                })}
              />
            </div>
          )}

          {historyRange && data && (
            <Panel
              title={t("history.panelTitle")}
              description={t("history.panelDescription")}
            >
              {data.history.length === 0 ? (
                <EmptyState title={t("history.noSkips.title")}>
                  {t("history.noSkips.text")}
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
            {t("estimated.heading")}
          </h2>
          <Panel
            title={t("estimated.panelTitle")}
            description={t("estimated.panelDescription")}
          >
            {q.isLoading && <TableSkeleton />}
            {data && data.estimated.length === 0 && (
              <EmptyState title={t("estimated.empty.title")}>
                {t("estimated.empty.text")}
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
