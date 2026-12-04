import { api } from "@/api/endpoints";
import { ChartCard, TooltipBox } from "@/components/charts/chart-kit";
import { HourBarChart } from "@/components/charts/HourBarChart";
import { EmptyState } from "@/components/States";
import { useApp } from "@/context/app-context";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { DateFormatter } from "@/lib/date";
import { formatMinutes, formatNumber, formatPercent } from "@/lib/format";
import { hourShares } from "@/lib/stats";

/** Share of listening per hour of day (time_per_hour_of_day; count or duration per metricUsed). */
export function ListeningByHour({ className }: { className?: string }) {
  const { user } = useApp();
  const metric = user?.settings.metricUsed ?? "number";
  const q = useIntervalQuery(["time-per-hour-of-day"], (i) =>
    api.timePerHourOfDay(i.start, i.end),
  );
  const data = hourShares(q.data ?? []);
  const total = data.reduce((a, d) => a + d.count, 0);
  const amount = (n: number) =>
    metric === "number"
      ? `${formatNumber(n)} Songs`
      : `${formatMinutes(n)} Min.`;
  const hourLabel = (h: number) =>
    `${DateFormatter.hourOfDay(h)} bis ${DateFormatter.hourOfDay((h + 1) % 24)}`;

  return (
    <ChartCard
      title="Tagesverteilung"
      description={
        metric === "number"
          ? "Anteil der Songs je Uhrzeit"
          : "Anteil der Hörzeit je Uhrzeit"
      }
      className={className}
      loading={q.isLoading}
      error={q.error}
      onRetry={q.refetch}
      stale={q.stale}
      empty={
        !q.isLoading && !q.error && total === 0 ? (
          <EmptyState title="Keine Daten in diesem Zeitraum">
            Hier siehst du, zu welcher Tageszeit du Musik hörst.
          </EmptyState>
        ) : undefined
      }
      table={{
        columns: [
          "Uhrzeit",
          "Anteil",
          metric === "number" ? "Songs" : "Minuten",
        ],
        rows: data.map((d) => [
          hourLabel(d.hour),
          formatPercent(d.value, 1),
          metric === "number" ? formatNumber(d.count) : formatMinutes(d.count),
        ]),
      }}
    >
      <HourBarChart
        data={data}
        renderTooltip={(d, color) => (
          <TooltipBox
            title={hourLabel(d.hour)}
            rows={[
              {
                color,
                value: formatPercent(d.value, 1),
                label: "deines Hörens",
              },
            ]}
            footer={`${amount(d.count)} von ${amount(total)}`}
          />
        )}
      />
    </ChartCard>
  );
}
