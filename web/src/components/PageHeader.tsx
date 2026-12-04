import { useEffect, type ReactNode } from "react";
import { useApp } from "@/context/app-context";
import { intervalToDisplay } from "@/lib/date";
import { cn } from "@/lib/utils";
import { IntervalSelector } from "./IntervalSelector";

interface Props {
  title: ReactNode;
  /** Plain text for document.title (when title is not a string). */
  documentTitle?: string;
  subtitle?: ReactNode;
  leading?: ReactNode;
  actions?: ReactNode;
  /** Shows the global interval selector (default true). */
  showInterval?: boolean;
  className?: string;
}

export function PageHeader({
  title,
  documentTitle,
  subtitle,
  leading,
  actions,
  showInterval = true,
  className,
}: Props) {
  const { intervalDetail, setIntervalDetail, interval } = useApp();
  const docTitle =
    documentTitle ?? (typeof title === "string" ? title : undefined);
  useEffect(() => {
    if (docTitle) document.title = `${docTitle} – Your Spotify`;
  }, [docTitle]);

  return (
    <header
      className={cn(
        "flex flex-wrap items-end justify-between gap-x-6 gap-y-4 pb-6",
        className,
      )}
    >
      <div className="flex min-w-0 items-center gap-4">
        {leading}
        <div className="min-w-0">
          <h1 className="display text-3xl font-bold break-words sm:text-[2.6rem]">
            {title}
          </h1>
          {subtitle && (
            <div className="text-muted-foreground mt-2 text-[15px]">
              {subtitle}
            </div>
          )}
        </div>
      </div>
      {(actions || showInterval) && (
        <div className="flex w-full flex-wrap items-center gap-3 sm:w-auto">
          {actions}
          {showInterval && (
            <div className="flex w-full flex-col gap-1 sm:w-auto sm:items-end">
              <IntervalSelector
                value={intervalDetail}
                onChange={setIntervalDetail}
              />
              <span className="text-muted-foreground tabular text-xs">
                {intervalToDisplay(interval.start, interval.end)}
              </span>
            </div>
          )}
        </div>
      )}
    </header>
  );
}
