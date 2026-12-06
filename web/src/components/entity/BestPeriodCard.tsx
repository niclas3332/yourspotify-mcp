import { useTranslation } from "react-i18next";
import type { BestPeriod } from "@/api/types";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { buildFromDateId } from "@/lib/stats";
import { Panel } from "../Panel";

/** The two months with the most plays, with their share of all plays of the entity. */
export function BestPeriodCard({ periods }: { periods: BestPeriod[] }) {
  const { t } = useTranslation("entity");
  const top = periods.slice(0, 2);
  return (
    <Panel
      title={t("bestPeriod.title")}
      description={t("bestPeriod.description")}
    >
      {top.length === 0 ? (
        <p className="text-muted-foreground text-sm">{t("noData")}</p>
      ) : (
        <ol className="grid gap-3">
          {top.map((p, i) => {
            const share =
              p.total > 0 ? Math.floor((p.count / p.total) * 100) : 0;
            return (
              <li
                key={`${p._id.year}-${p._id.month ?? 0}`}
                className="grid gap-1.5"
              >
                <div className="flex items-baseline justify-between gap-3">
                  <span className={i === 0 ? "font-semibold" : "font-medium"}>
                    {DateFormatter.monthYear(buildFromDateId(p._id))}
                  </span>
                  <span className="tabular text-muted-foreground text-sm">
                    {t("bestPeriod.countShare", {
                      count: p.count,
                      n: formatNumber(p.count),
                      share,
                    })}
                  </span>
                </div>
                <div
                  className="bg-muted h-1.5 overflow-hidden rounded-full"
                  aria-hidden
                >
                  <div
                    className="bg-primary h-full rounded-full"
                    style={{ width: `${Math.max(2, share)}%` }}
                  />
                </div>
              </li>
            );
          })}
        </ol>
      )}
    </Panel>
  );
}
