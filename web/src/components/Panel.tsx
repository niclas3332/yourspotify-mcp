import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

interface PanelProps {
  title?: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  children?: ReactNode;
  className?: string;
  bodyClassName?: string;
  /** id for aria-labelledby of the section */
  id?: string;
}

/** A titled section on a page (card surface, hairline border). */
export function Panel({
  title,
  description,
  actions,
  children,
  className,
  bodyClassName,
  id,
}: PanelProps) {
  const headingId = id ? `${id}-title` : undefined;
  return (
    <section
      aria-labelledby={headingId}
      className={cn(
        "bg-card text-card-foreground flex min-w-0 flex-col rounded-xl border",
        className,
      )}
    >
      {(title || actions) && (
        <header className="flex items-start justify-between gap-3 px-5 pt-4">
          <div className="min-w-0">
            {title && (
              <h2
                id={headingId}
                className="text-[15px] leading-6 font-semibold"
              >
                {title}
              </h2>
            )}
            {description && (
              <p className="text-muted-foreground mt-0.5 text-sm">
                {description}
              </p>
            )}
          </div>
          {actions && (
            <div className="flex shrink-0 items-center gap-2">{actions}</div>
          )}
        </header>
      )}
      <div className={cn("min-w-0 flex-1 px-5 pt-3 pb-5", bodyClassName)}>
        {children}
      </div>
    </section>
  );
}
