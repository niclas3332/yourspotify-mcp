import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import type { RankResponse } from "@/api/types";
import { formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Panel } from "../Panel";
import { ErrorState, Spinner } from "../States";

interface Props {
  /** Id of the entity this page shows (highlighted row). */
  currentId: string;
  rank: RankResponse | undefined;
  loading: boolean;
  error: unknown;
  retry: () => void;
  /** Name and link target of a neighbour id; undefined while it loads. */
  resolve: (
    id: string,
  ) => { name: string; href: string; cover?: ReactNode } | undefined;
  /** e.g. "Rang unter deinen Artists" */
  description: string;
}

/** Position in the all-time ranking with the direct neighbours (your_spotify ArtistRank/AlbumRank/TrackRank). */
export function RankWidget({
  currentId,
  rank,
  loading,
  error,
  retry,
  resolve,
  description,
}: Props) {
  const { t } = useTranslation("entity");
  return (
    <Panel title={t("rank.title")} description={description}>
      {loading ? (
        <Spinner className="py-4" />
      ) : error ? (
        <ErrorState error={error} retry={retry} />
      ) : !rank || rank.results.length === 0 ? (
        <p className="text-muted-foreground text-sm">{t("rank.none")}</p>
      ) : (
        <ol className="grid gap-1">
          {rank.results.map((r, k) => {
            const position =
              rank.index + k + (rank.isMax ? 1 : 0) + (rank.isMin ? -1 : 0);
            const info = resolve(r.id);
            const current = r.id === currentId;
            return (
              <li
                key={r.id}
                aria-current={current ? "true" : undefined}
                className={cn(
                  "grid grid-cols-[3rem_auto_minmax(0,1fr)_auto] items-center gap-3 rounded-lg px-2 py-1.5",
                  current ? "bg-signal-soft" : "",
                )}
              >
                <span
                  className={cn(
                    "tabular text-right text-sm font-semibold",
                    current ? "text-signal" : "text-muted-foreground",
                  )}
                >
                  #{formatNumber(position)}
                </span>
                <span className="flex">{info?.cover}</span>
                <span className="min-w-0 truncate text-sm">
                  {info ? (
                    current ? (
                      <span className="font-semibold">{info.name}</span>
                    ) : (
                      <Link to={info.href} className="hover:underline">
                        {info.name}
                      </Link>
                    )
                  ) : (
                    <span
                      className="bg-muted inline-block h-3 w-28 animate-pulse rounded"
                      aria-label={t("rank.loading")}
                    />
                  )}
                </span>
                <span className="tabular text-muted-foreground text-sm">
                  {t("times", { count: r.count, n: formatNumber(r.count) })}
                </span>
              </li>
            );
          })}
        </ol>
      )}
    </Panel>
  );
}
