import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { TrackRef } from "@/api/types";
import { PlayCover } from "@/components/Cover";
import { InfiniteSentinel } from "@/components/InfiniteSentinel";
import { DateFormatter } from "@/lib/date";
import { formatTrackLength, imageFromUrl, joinNames } from "@/lib/format";
import { cn } from "@/lib/utils";

const STEP = 100;

const GRID =
  "grid items-center gap-x-3 grid-cols-[2.5rem_36px_minmax(0,1fr)_3rem] lg:grid-cols-[2.5rem_36px_minmax(0,1.3fr)_minmax(0,1fr)_6rem_3rem]";

export interface TrackRefRow {
  track: TrackRef;
  /** shown in the first column (1-based) */
  position?: number;
  addedAt?: string | null;
}

/** Plain list of Spotify songs (backup versions); renders 100 rows per step. */
export function TrackRefList({
  rows,
  label,
  mark,
}: {
  rows: TrackRefRow[];
  label: string;
  mark?: "added" | "removed";
}) {
  const { t } = useTranslation("backups");
  const [limit, setLimit] = useState(STEP);
  const showAdded = rows.some((r) => r.addedAt !== undefined);
  return (
    <>
      <div role="table" aria-label={label}>
        <div
          role="row"
          className={cn(
            GRID,
            "text-muted-foreground border-b px-2 pb-2 text-xs font-medium",
          )}
        >
          <span role="columnheader" className="text-right">
            {t("trackList.number")}
          </span>
          <span role="columnheader">
            <span className="sr-only">{t("trackList.cover")}</span>
          </span>
          <span role="columnheader">{t("trackList.title")}</span>
          <span role="columnheader" className="hidden lg:block">
            {t("trackList.album")}
          </span>
          <span role="columnheader" className="hidden lg:block">
            {showAdded ? t("trackList.added") : ""}
          </span>
          <span role="columnheader" className="text-right">
            {t("trackList.duration")}
          </span>
        </div>
        <div role="rowgroup">
          {rows.slice(0, limit).map((r, i) => (
            <div
              key={`${r.track.id}-${i}`}
              role="row"
              className={cn(GRID, "hover:bg-accent/60 rounded-lg px-2 py-1.5")}
            >
              <span
                role="cell"
                className="tabular text-muted-foreground text-right text-sm"
              >
                {mark === "added" ? (
                  <span
                    className="text-good font-semibold"
                    aria-label={t("trackList.markAdded")}
                  >
                    +
                  </span>
                ) : mark === "removed" ? (
                  <span
                    className="text-bad font-semibold"
                    aria-label={t("trackList.markRemoved")}
                  >
                    −
                  </span>
                ) : (
                  (r.position ?? i + 1)
                )}
              </span>
              <span role="cell">
                <PlayCover
                  trackId={r.track.id}
                  trackName={r.track.name}
                  images={imageFromUrl(r.track.album.image)}
                  size={36}
                />
              </span>
              <span role="cell" className="min-w-0">
                <span
                  className="block truncate font-medium"
                  title={r.track.name}
                >
                  {r.track.name}
                </span>
                <span className="text-muted-foreground block truncate text-sm">
                  {joinNames(r.track.artists)}
                </span>
              </span>
              <span
                role="cell"
                className="text-muted-foreground hidden truncate text-sm lg:block"
                title={r.track.album.name}
              >
                {r.track.album.name}
              </span>
              <span
                role="cell"
                className="text-muted-foreground tabular hidden text-sm lg:block"
              >
                {r.addedAt
                  ? DateFormatter.dayMonthYear(new Date(r.addedAt))
                  : ""}
              </span>
              <span
                role="cell"
                className="text-muted-foreground tabular text-right text-sm"
              >
                {formatTrackLength(r.track.duration_ms)}
              </span>
            </div>
          ))}
        </div>
      </div>
      <InfiniteSentinel
        hasMore={rows.length > limit}
        loading={false}
        onVisible={() => setLimit((l) => l + STEP)}
      />
    </>
  );
}
