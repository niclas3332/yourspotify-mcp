import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router";
import { ChevronLeft, ChevronRight, X } from "lucide-react";
import { api } from "@/api/endpoints";
import { Heatmap, HeatmapLegend } from "@/components/calendar/Heatmap";
import { History } from "@/components/History";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { StatTile } from "@/components/StatTile";
import { ErrorState } from "@/components/States";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { useApp } from "@/context/app-context";
import {
  buildYearGrid,
  currentStreakHint,
  dayToLocalDate,
  daysSoFar,
  minutesLabel,
  streakDisplay,
  todayIn,
  zonedDayRange,
} from "@/lib/calendar";
import { DateFormatter } from "@/lib/date";
import { formatDuration, formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";

const DAY_RE = /^\d{4}-\d{2}-\d{2}$/;

export default function Calendar() {
  const { t } = useTranslation("calendar");
  const { user } = useApp();
  const [params, setParams] = useSearchParams();
  const fallbackTz = user?.settings.timezone ?? undefined;
  const currentYear = Number(todayIn(fallbackTz).slice(0, 4));
  const yearParam = Number(params.get("year"));
  const year =
    Number.isInteger(yearParam) && yearParam > 1900 && yearParam < 3000
      ? yearParam
      : currentYear;
  const dayParam = params.get("day");
  const day =
    dayParam && DAY_RE.test(dayParam) && dayParam.startsWith(`${year}-`)
      ? dayParam
      : null;

  const q = useQuery({
    queryKey: ["calendar", year],
    queryFn: () => api.calendar(year),
    placeholderData: keepPreviousData,
  });
  const data = q.data;
  const timezone = data?.timezone ?? fallbackTz;
  const today = todayIn(timezone);
  const grid = useMemo(
    () => (data ? buildYearGrid(data.year, data.days) : null),
    [data],
  );
  const years = useMemo(() => {
    const set = new Set([...(data?.years ?? []), year]);
    return [...set].sort((a, b) => a - b);
  }, [data?.years, year]);

  const update = (patch: { year?: number; day?: string | null }) => {
    const next = new URLSearchParams(params);
    if (patch.year !== undefined) {
      next.set("year", String(patch.year));
      next.delete("day");
    }
    if (patch.day !== undefined) {
      if (patch.day) next.set("day", patch.day);
      else next.delete("day");
    }
    setParams(next, { replace: true });
  };

  const yearIdx = years.indexOf(year);
  const prevYear = yearIdx > 0 ? years[yearIdx - 1] : undefined;
  const nextYear =
    yearIdx >= 0 && yearIdx < years.length - 1 ? years[yearIdx + 1] : undefined;
  const loading = q.isLoading;
  const stale = q.isPlaceholderData;
  const range = day ? zonedDayRange(day, timezone) : null;

  const longest = streakDisplay(data?.longestStreak ?? null);
  const ever = streakDisplay(data?.longestStreakEver ?? null);
  const current = streakDisplay(data?.currentStreak ?? null);

  return (
    <>
      <PageHeader
        title={t("title")}
        subtitle={t("subtitle")}
        showInterval={false}
        actions={
          <div className="flex items-center gap-1.5">
            <Button
              variant="outline"
              size="icon"
              disabled={prevYear === undefined}
              onClick={() =>
                prevYear !== undefined && update({ year: prevYear })
              }
              aria-label={t("prevYear")}
            >
              <ChevronLeft className="size-4" />
            </Button>
            <Select
              value={String(year)}
              onValueChange={(v) => update({ year: Number(v) })}
            >
              <SelectTrigger className="w-28" aria-label={t("selectYear")}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent position="popper">
                {years.map((y) => (
                  <SelectItem key={y} value={String(y)}>
                    {y}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Button
              variant="outline"
              size="icon"
              disabled={nextYear === undefined}
              onClick={() =>
                nextYear !== undefined && update({ year: nextYear })
              }
              aria-label={t("nextYear")}
            >
              <ChevronRight className="size-4" />
            </Button>
          </div>
        }
      />

      {q.error && !data && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}

      <div
        className={cn("grid gap-6 transition-opacity", stale && "opacity-60")}
      >
        <section
          aria-label={t("stats.label")}
          className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3"
        >
          <StatTile
            label={t("stats.plays", { year })}
            loading={loading}
            value={data && formatNumber(data.totals.count)}
            secondary={data && formatDuration(data.totals.durationMs)}
          />
          <StatTile
            label={t("stats.activeDays")}
            loading={loading}
            value={data && formatNumber(data.totals.activeDays)}
            secondary={
              data &&
              t("stats.ofDays", {
                n: formatNumber(daysSoFar(data.year, today)),
              })
            }
          />
          <StatTile
            label={t("stats.topDay")}
            loading={loading}
            value={
              data &&
              (data.topDay
                ? t("stats.topDayPlays", {
                    count: data.topDay.count,
                    n: formatNumber(data.topDay.count),
                  })
                : "–")
            }
            secondary={
              data?.topDay && (
                <button
                  type="button"
                  className="hover:text-foreground underline-offset-4 hover:underline"
                  onClick={() => update({ day: data.topDay!.date })}
                >
                  {DateFormatter.dayMonthYear(dayToLocalDate(data.topDay.date))}
                  , {minutesLabel(data.topDay.durationMs)}
                </button>
              )
            }
          />
          <StatTile
            label={t("stats.longestStreak", { year })}
            loading={loading}
            value={longest.value}
            secondary={longest.detail}
          />
          <StatTile
            label={t("stats.longestStreakEver")}
            loading={loading}
            value={ever.value}
            secondary={ever.detail}
          />
          <StatTile
            label={t("stats.currentStreak")}
            loading={loading}
            value={current.value}
            secondary={data && currentStreakHint(data.currentStreak, today)}
          />
        </section>

        <Panel
          title={t("panel.title", { year })}
          description={
            <>
              {t("panel.description")}
              {timezone && <> {t("panel.timezone", { timezone })}</>}
            </>
          }
          actions={<HeatmapLegend />}
        >
          {loading || !grid ? (
            <Skeleton className="h-36 w-full rounded-lg" />
          ) : (
            <Heatmap
              grid={grid}
              selected={day}
              onSelect={(d) => update({ day: d === day ? null : d })}
              today={today}
            />
          )}
        </Panel>

        {day && range && (
          <div className="grid gap-2">
            <div className="flex justify-end">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => update({ day: null })}
              >
                <X className="mr-1.5 size-4" aria-hidden />
                {t("closeDay")}
              </Button>
            </div>
            <History
              key={day}
              fixedRange={range}
              title={t("day.title", {
                date: DateFormatter.longDate(dayToLocalDate(day)),
              })}
              description={t("day.description", {
                timezone: timezone ?? t("day.yourTimezone"),
              })}
            />
          </div>
        )}
      </div>
    </>
  );
}
