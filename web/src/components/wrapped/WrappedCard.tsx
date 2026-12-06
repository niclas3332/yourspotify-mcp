import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Share2, Sparkles } from "lucide-react";
import type { WrappedEntry } from "@/api/types";
import { relativeTime } from "@/lib/date";
import { cn } from "@/lib/utils";
import { formatWrappedPeriod } from "@/lib/wrapped";

/** Cover of a Wrapped: its cover image, else a gradient with an icon. */
export function WrappedArt({
  entry,
  className,
}: {
  entry: WrappedEntry;
  className?: string;
}) {
  const [failed, setFailed] = useState(false);
  if (entry.coverUrl && !failed) {
    return (
      <img
        src={entry.coverUrl}
        alt=""
        loading="lazy"
        referrerPolicy="no-referrer"
        onError={() => setFailed(true)}
        className={cn("bg-muted object-cover object-[50%_30%]", className)}
      />
    );
  }
  return (
    <span
      aria-hidden
      className={cn(
        "flex items-center justify-center bg-[radial-gradient(circle_at_30%_20%,#ff3d8b,transparent_55%),radial-gradient(circle_at_80%_90%,#6c3cff,transparent_60%),#1b0f3b] text-white/90",
        className,
      )}
    >
      <Sparkles className="size-8" />
    </span>
  );
}

/** Card of the Wrapped list; the whole card opens the Wrapped. */
export function WrappedCard({ entry }: { entry: WrappedEntry }) {
  const { t } = useTranslation("wrapped");
  const period = formatWrappedPeriod(entry.periodFrom, entry.periodTo);
  return (
    <Link
      to={`/wrapped/${encodeURIComponent(entry.id)}`}
      className="bg-card hover:bg-accent/40 group flex w-full flex-col overflow-hidden rounded-xl border transition-colors"
    >
      <WrappedArt
        entry={entry}
        className="aspect-[16/9] w-full transition-transform duration-300 group-hover:scale-[1.02]"
      />
      <div className="flex flex-1 flex-col gap-1.5 p-4">
        <div className="flex items-start justify-between gap-3">
          <h2 className="display text-lg leading-tight font-bold">
            {entry.title}
          </h2>
          {entry.shared && (
            <span className="bg-good/10 text-good inline-flex shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-xs font-medium">
              <Share2 className="size-3" aria-hidden />
              {t("card.shared")}
            </span>
          )}
        </div>
        {period && (
          <p className="text-muted-foreground tabular text-sm">{period}</p>
        )}
        {entry.summary && (
          <p className="line-clamp-2 text-sm leading-relaxed">
            {entry.summary}
          </p>
        )}
        <p className="text-muted-foreground mt-auto pt-2 text-xs">
          {[
            entry.createdBy ? t("byline.by", { name: entry.createdBy }) : null,
            t("byline.updated", {
              time: relativeTime(new Date(entry.updatedAt)),
            }),
          ]
            .filter(Boolean)
            .join(" · ")}
        </p>
      </div>
    </Link>
  );
}
