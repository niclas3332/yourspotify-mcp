import type { ReactNode } from "react";
import { ArrowDownRight, ArrowUpRight, Minus } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

interface Props {
  label: string;
  value?: ReactNode;
  unit?: string;
  secondary?: ReactNode;
  /** Percent change vs. previous period (getPercentMore). */
  delta?: number;
  /** The compared period, e.g. "im gleich langen Zeitraum davor (…)". */
  deltaHint?: string;
  loading?: boolean;
  className?: string;
}

/** Stat tile: label, big value, optional signed change vs. the previous period. */
export function StatTile({
  label,
  value,
  unit,
  secondary,
  delta,
  deltaHint,
  loading,
  className,
}: Props) {
  return (
    <section
      className={cn(
        "bg-card flex flex-col justify-between gap-4 rounded-xl border px-5 py-4",
        className,
      )}
    >
      <h2 className="text-muted-foreground text-sm font-medium">{label}</h2>
      {loading ? (
        <div className="grid gap-2">
          <Skeleton className="h-10 w-32" />
          <Skeleton className="h-4 w-48" />
        </div>
      ) : (
        <div className="grid gap-1.5">
          <p className="flex flex-wrap items-baseline gap-x-2">
            <span className="display text-[2.75rem] font-semibold">
              {value}
            </span>
            {unit && (
              <span className="text-muted-foreground text-lg">{unit}</span>
            )}
            {secondary && (
              <span className="text-muted-foreground text-sm">{secondary}</span>
            )}
          </p>
          {delta !== undefined && <Delta value={delta} hint={deltaHint} />}
        </div>
      )}
    </section>
  );
}

export function Delta({ value, hint }: { value: number; hint?: string }) {
  const { t } = useTranslation("components");
  const Icon = value > 0 ? ArrowUpRight : value < 0 ? ArrowDownRight : Minus;
  const period = hint ?? t("statTile.previousPeriod");
  const text =
    value > 0
      ? t("statTile.more", { period })
      : value < 0
        ? t("statTile.less", { period })
        : t("statTile.same", { period });
  return (
    <p className="text-muted-foreground flex items-center gap-1 text-sm">
      <Icon
        className={cn(
          "size-4 shrink-0",
          value > 0
            ? "text-good"
            : value < 0
              ? "text-bad"
              : "text-muted-foreground",
        )}
        aria-hidden
      />
      <span>
        {value !== 0 && (
          <strong className="text-foreground font-semibold">
            {t("common:format.percent", { value: Math.abs(value) })}{" "}
          </strong>
        )}
        {text}
      </span>
    </p>
  );
}
