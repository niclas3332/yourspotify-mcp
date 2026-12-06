import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import { Cover } from "@/components/Cover";
import { ArtistLink } from "@/components/Links";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState } from "@/components/States";
import { Skeleton } from "@/components/ui/skeleton";
import { useApp } from "@/context/app-context";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { formatMinutes, formatNumber, formatPercent } from "@/lib/format";
import { percentOf } from "@/lib/stats";
import { cn } from "@/lib/utils";

const NB = 20;

/** Ranked horizontal bars of the top artists (top/artists), measured by metricUsed. */
export function BestArtistsList({ className }: { className?: string }) {
  const { t } = useTranslation("charts");
  const { user } = useApp();
  const metric = user?.settings.metricUsed ?? "number";
  const q = useIntervalQuery(["top-artists", NB], (i) =>
    api.topArtists(i.start, i.end, NB, 0),
  );
  const rows = q.data ?? [];
  const measure = (r: (typeof rows)[number]) =>
    metric === "number" ? r.count : r.duration_ms;
  const max = Math.max(1, ...rows.map(measure));

  return (
    <Panel
      title={t("bestArtists.title")}
      description={
        metric === "number" ? t("bestArtists.byCount") : t("bestArtists.byTime")
      }
      className={className}
    >
      {q.error ? (
        <ErrorState error={q.error} retry={q.refetch} />
      ) : q.isLoading ? (
        <ul className="grid gap-3">
          {Array.from({ length: 8 }, (_, i) => (
            <li key={i} className="flex items-center gap-3">
              <Skeleton className="size-9 rounded-full" />
              <div className="grid flex-1 gap-1.5">
                <Skeleton className="h-4 w-1/3" />
                <Skeleton className="h-2 w-full" />
              </div>
            </li>
          ))}
        </ul>
      ) : rows.length === 0 ? (
        <EmptyState title={t("noData")}>{t("bestArtists.empty")}</EmptyState>
      ) : (
        <ol
          className={cn(
            "grid gap-2.5 transition-opacity",
            q.stale && "opacity-50",
          )}
        >
          {rows.map((r, i) => {
            const value = measure(r);
            const share =
              metric === "number"
                ? percentOf(r.count, r.total_count)
                : percentOf(r.duration_ms, r.total_duration_ms);
            return (
              <li
                key={r.artist.id}
                className="grid grid-cols-[1.5rem_36px_minmax(0,1fr)] items-center gap-3"
              >
                <span className="text-muted-foreground tabular text-right text-sm">
                  {i + 1}
                </span>
                <Cover
                  images={r.artist.images}
                  size={36}
                  kind="artist"
                  alt=""
                />
                <div className="min-w-0">
                  <div className="flex items-baseline justify-between gap-3">
                    <ArtistLink
                      artist={r.artist}
                      className="truncate text-sm font-medium"
                    />
                    <span className="tabular shrink-0 text-sm">
                      {metric === "number"
                        ? t("bestArtists.times", {
                            count: r.count,
                            n: formatNumber(r.count),
                          })
                        : t("bestArtists.minutes", {
                            n: formatMinutes(r.duration_ms),
                          })}
                      <span className="text-muted-foreground">
                        {" "}
                        ({formatPercent(share, 1)})
                      </span>
                    </span>
                  </div>
                  <div
                    className="bg-muted mt-1.5 h-1.5 w-full overflow-hidden rounded-full"
                    aria-hidden
                  >
                    <div
                      className="bg-series-1 h-full rounded-full"
                      style={{ width: `${(value / max) * 100}%` }}
                    />
                  </div>
                </div>
              </li>
            );
          })}
        </ol>
      )}
    </Panel>
  );
}
