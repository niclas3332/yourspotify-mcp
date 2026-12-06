import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { formatDuration, formatNumber, formatPercent } from "@/lib/format";
import { percentOf } from "@/lib/stats";
import { cn } from "@/lib/utils";

/** Header row of a top table (role="row" with column headers). */
export function TopHeader({
  className,
  children,
}: {
  className: string;
  children: ReactNode;
}) {
  return (
    <div
      role="row"
      className={cn(
        "text-muted-foreground grid items-center gap-3 border-b px-2 pb-2 text-xs font-medium",
        className,
      )}
    >
      {children}
    </div>
  );
}

export function ColumnHeader({
  children,
  className,
}: {
  children?: ReactNode;
  className?: string;
}) {
  return (
    <span role="columnheader" className={className}>
      {children}
    </span>
  );
}

export function Cell({
  children,
  className,
}: {
  children?: ReactNode;
  className?: string;
}) {
  return (
    <span role="gridcell" className={cn("min-w-0", className)}>
      {children}
    </span>
  );
}

export function RankCell({ rank }: { rank: number }) {
  const { t } = useTranslation("stats");
  return (
    <Cell className="tabular text-muted-foreground text-right text-sm font-semibold">
      <span aria-label={t("rankCell.label", { rank })}>{rank}</span>
    </Cell>
  );
}

/** Count plus share of the total (two decimals). */
export function CountShare({
  count,
  total,
  className,
}: {
  count: number;
  total: number;
  className?: string;
}) {
  return (
    <Cell className={cn("text-right", className)}>
      <span className="tabular block text-sm font-medium">
        {formatNumber(count)}
      </span>
      <span className="tabular text-muted-foreground hidden text-xs sm:block">
        {formatPercent(percentOf(count, total))}
      </span>
    </Cell>
  );
}

/** Listening time plus share of the total time. */
export function DurationShare({
  ms,
  total,
  className,
}: {
  ms: number;
  total: number;
  className?: string;
}) {
  return (
    <Cell className={cn("text-right", className)}>
      <span className="tabular block text-sm">{formatDuration(ms)}</span>
      <span className="tabular text-muted-foreground block text-xs">
        {formatPercent(percentOf(ms, total))}
      </span>
    </Cell>
  );
}
