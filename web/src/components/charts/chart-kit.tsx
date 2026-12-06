// Shared chart pieces (Recharts): theme colors from CSS variables, the chart
// card with loading/empty/table states, and the tooltip.
import { useEffect, useState, type ReactNode } from "react";
import { Table2, LineChart as LineIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";
import { ErrorState } from "../States";

export interface ChartColors {
  series: string[];
  other: string;
  grid: string;
  axis: string;
  text: string;
  muted: string;
  surface: string;
}

function readColors(): ChartColors {
  const css = getComputedStyle(document.documentElement);
  const v = (name: string) => css.getPropertyValue(name).trim();
  return {
    series: [1, 2, 3, 4, 5, 6, 7, 8].map((i) => v(`--series-${i}`)),
    other: v("--series-other"),
    grid: v("--grid"),
    axis: v("--axis"),
    text: v("--foreground"),
    muted: v("--muted-foreground"),
    surface: v("--card"),
  };
}

/** Current chart colors; updates when the dark class on <html> changes. */
export function useChartColors(): ChartColors {
  const [colors, setColors] = useState(readColors);
  useEffect(() => {
    const obs = new MutationObserver(() => setColors(readColors()));
    obs.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["class"],
    });
    return () => obs.disconnect();
  }, []);
  return colors;
}

/** Axis props: recessive hairlines, muted tick labels, tabular figures. */
export function axisProps(colors: ChartColors) {
  return {
    stroke: colors.axis,
    tick: {
      fill: colors.muted,
      fontSize: 12,
      style: { fontVariantNumeric: "tabular-nums" },
    },
    tickLine: false,
    axisLine: { stroke: colors.axis },
  } as const;
}

export interface TableData {
  columns: string[];
  rows: (string | number)[][];
}

interface ChartCardProps {
  title: string;
  description?: ReactNode;
  actions?: ReactNode;
  loading?: boolean;
  error?: unknown;
  onRetry?: () => void;
  /** Shown instead of the chart when there is nothing to plot. */
  empty?: ReactNode;
  /** Previous data while refetching: dimmed, no skeleton. */
  stale?: boolean;
  /** Table view of the chart data (accessible twin). */
  table?: TableData;
  height?: number;
  className?: string;
  children?: ReactNode;
  /** Legend row under the title (≥ 2 series). */
  legend?: ReactNode;
}

export function ChartCard({
  title,
  description,
  actions,
  loading,
  error,
  onRetry,
  empty,
  stale,
  table,
  height = 260,
  className,
  children,
  legend,
}: ChartCardProps) {
  const { t } = useTranslation("charts");
  const [showTable, setShowTable] = useState(false);
  let body: ReactNode;
  if (error) body = <ErrorState error={error} retry={onRetry} />;
  else if (loading)
    body = <Skeleton className="w-full rounded-lg" style={{ height }} />;
  else if (empty)
    body = (
      <div style={{ minHeight: height }} className="flex items-center">
        {empty}
      </div>
    );
  else if (showTable && table)
    body = <DataTable data={table} maxHeight={height} />;
  else
    body = (
      <div
        className={cn("transition-opacity", stale && "opacity-50")}
        style={{ height }}
      >
        {children}
      </div>
    );

  return (
    <section
      className={cn(
        "bg-card flex min-w-0 flex-col rounded-xl border",
        className,
      )}
      aria-label={title}
    >
      <header className="flex items-start justify-between gap-3 px-5 pt-4">
        <div className="min-w-0">
          <h2 className="text-[15px] leading-6 font-semibold">{title}</h2>
          {description && (
            <p className="text-muted-foreground mt-0.5 text-sm">
              {description}
            </p>
          )}
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {actions}
          {table && !loading && !error && !empty && (
            <button
              type="button"
              onClick={() => setShowTable((s) => !s)}
              aria-pressed={showTable}
              title={
                showTable ? t("chartCard.showChart") : t("chartCard.showTable")
              }
              className="text-muted-foreground hover:text-foreground hover:bg-accent inline-flex size-8 items-center justify-center rounded-md"
            >
              {showTable ? (
                <LineIcon className="size-4" aria-hidden />
              ) : (
                <Table2 className="size-4" aria-hidden />
              )}
              <span className="sr-only">
                {showTable
                  ? t("chartCard.showChart")
                  : t("chartCard.showTable")}
              </span>
            </button>
          )}
        </div>
      </header>
      {legend && !loading && !error && !empty && !showTable && (
        <div className="px-5 pt-2">{legend}</div>
      )}
      <div className="min-w-0 flex-1 px-3 pt-3 pb-4 sm:px-4">{body}</div>
    </section>
  );
}

export function DataTable({
  data,
  maxHeight,
}: {
  data: TableData;
  maxHeight: number;
}) {
  return (
    <div className="overflow-auto px-2" style={{ maxHeight }}>
      <table className="w-full text-sm">
        <thead className="bg-card sticky top-0">
          <tr>
            {data.columns.map((c, i) => (
              <th
                key={c}
                className={cn(
                  "text-muted-foreground py-1.5 font-medium",
                  i === 0 ? "text-left" : "text-right",
                )}
              >
                {c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {data.rows.map((row, r) => (
            <tr key={r} className="border-t">
              {row.map((cell, i) => (
                <td
                  key={i}
                  className={cn(
                    "tabular py-1.5",
                    i === 0 ? "text-left" : "text-right",
                  )}
                >
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export interface TooltipRow {
  color?: string;
  label: ReactNode;
  value: ReactNode;
}

/** Tooltip box: title, then rows with value first (strong) and a line key. */
export function TooltipBox({
  title,
  rows,
  footer,
}: {
  title: ReactNode;
  rows: TooltipRow[];
  footer?: ReactNode;
}) {
  return (
    <div className="bg-popover text-popover-foreground max-w-72 rounded-lg border px-3 py-2 text-sm shadow-lg">
      <p className="text-muted-foreground mb-1 text-xs">{title}</p>
      <ul className="grid gap-1">
        {rows.map((r, i) => (
          <li key={i} className="flex items-center gap-2">
            {r.color && (
              <span
                className="h-0.5 w-3 shrink-0 rounded-full"
                style={{ background: r.color }}
                aria-hidden
              />
            )}
            <span className="tabular font-semibold">{r.value}</span>
            <span className="text-muted-foreground truncate">{r.label}</span>
          </li>
        ))}
      </ul>
      {footer && (
        <div className="text-muted-foreground mt-1 text-xs">{footer}</div>
      )}
    </div>
  );
}

/** Legend: swatch (rect for areas/bars) + name in text color. */
export function Legend({
  items,
}: {
  items: { color: string; label: string }[];
}) {
  const { t } = useTranslation("charts");
  return (
    <ul
      className="flex flex-wrap gap-x-4 gap-y-1 text-xs"
      aria-label={t("legend")}
    >
      {items.map((i) => (
        <li
          key={i.label}
          className="text-muted-foreground flex min-w-0 items-center gap-1.5"
        >
          <span
            className="size-2.5 shrink-0 rounded-[3px]"
            style={{ background: i.color }}
            aria-hidden
          />
          <span className="max-w-40 truncate">{i.label}</span>
        </li>
      ))}
    </ul>
  );
}
