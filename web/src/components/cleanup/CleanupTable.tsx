import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { ArrowDown, ArrowRightLeft, ArrowUp, ShieldCheck } from "lucide-react";
import { PlayCover } from "@/components/Cover";
import { InfiniteSentinel } from "@/components/InfiniteSentinel";
import {
  selectableRowClass,
  useTrackSelection,
} from "@/components/TrackSelection";
import { DateFormatter, relativeTime } from "@/lib/date";
import {
  DEFAULT_DIR,
  likedElsewhereHint,
  likedElsewhereLabel,
  skipNumbers,
  type EvaluatedTrack,
  type SortDir,
  type SortKey,
} from "@/lib/cleanup";
import { formatNumber, imageFromUrl, joinNames } from "@/lib/format";
import { cn } from "@/lib/utils";

/** Rows rendered per step; more appear while scrolling (1000+ songs stay smooth). */
const STEP = 100;

const GRID =
  "grid items-center gap-x-3 grid-cols-[2.5rem_40px_minmax(0,1fr)_4rem] md:grid-cols-[2.5rem_40px_minmax(0,1fr)_6rem_6.5rem_7.5rem] xl:grid-cols-[2.5rem_40px_minmax(0,1fr)_6rem_6.5rem_7.5rem_6.5rem]";

function SortHeader({
  label,
  sortKey,
  sort,
  onSort,
  className,
}: {
  label: string;
  sortKey: SortKey;
  sort: { key: SortKey; dir: SortDir };
  onSort: (s: { key: SortKey; dir: SortDir }) => void;
  className?: string;
}) {
  const active = sort.key === sortKey;
  const Icon = sort.dir === "asc" ? ArrowUp : ArrowDown;
  return (
    <span
      role="columnheader"
      aria-sort={
        active ? (sort.dir === "asc" ? "ascending" : "descending") : "none"
      }
      className={className}
    >
      <button
        type="button"
        onClick={() =>
          onSort(
            active
              ? { key: sortKey, dir: sort.dir === "asc" ? "desc" : "asc" }
              : { key: sortKey, dir: DEFAULT_DIR[sortKey] },
          )
        }
        className={cn(
          "hover:text-foreground inline-flex items-center gap-1 rounded-sm",
          active && "text-foreground font-semibold",
          className?.includes("text-right") && "flex-row-reverse",
        )}
      >
        {label}
        {active && <Icon className="size-3" aria-hidden />}
      </button>
    </span>
  );
}

function Chip({
  children,
  tone = "reason",
  title,
}: {
  children: ReactNode;
  tone?: "reason" | "protect" | "elsewhere";
  title?: string;
}) {
  return (
    <span
      title={title}
      className={cn(
        "inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-xs leading-4 whitespace-nowrap",
        tone === "reason" && "bg-signal-soft text-signal",
        tone === "protect" && "bg-muted text-muted-foreground",
        tone === "elsewhere" &&
          "text-foreground border-good/40 border border-dashed",
      )}
    >
      {children}
    </span>
  );
}

interface Props {
  rows: EvaluatedTrack[];
  sort: { key: SortKey; dir: SortDir };
  onSort: (s: { key: SortKey; dir: SortDir }) => void;
  selection: ReturnType<typeof useTrackSelection>;
  skipOnlySource: boolean;
  skipIncludeHistory: boolean;
  /** since when the source of plays is known (for the "hier/woanders" line) */
  contextSince: string | null;
}

/** Songs of the source with reason chips; multi-select like the other track lists. */
export function CleanupTable({
  rows,
  sort,
  onSort,
  selection,
  skipOnlySource,
  skipIncludeHistory,
  contextSince,
}: Props) {
  const { t } = useTranslation("cleanup");
  const [limit, setLimit] = useState(STEP);
  const shown = rows.slice(0, limit);

  return (
    <>
      <div
        role="grid"
        aria-label={t("table.label")}
        aria-multiselectable
        aria-rowcount={rows.length}
      >
        <div
          role="row"
          className={cn(
            GRID,
            "text-muted-foreground border-b px-2 pb-2 text-xs font-medium",
          )}
        >
          <SortHeader
            label={t("table.number")}
            sortKey="position"
            sort={sort}
            onSort={onSort}
            className="text-right"
          />
          <span role="columnheader">
            <span className="sr-only">{t("table.cover")}</span>
          </span>
          <span role="columnheader">{t("table.title")}</span>
          <SortHeader
            label={t("table.added")}
            sortKey="added"
            sort={sort}
            onSort={onSort}
            className="hidden md:block"
          />
          <SortHeader
            label={t("table.plays")}
            sortKey="plays"
            sort={sort}
            onSort={onSort}
            className="text-right"
          />
          <SortHeader
            label={t("table.lastPlayed")}
            sortKey="lastPlayed"
            sort={sort}
            onSort={onSort}
            className="hidden md:block"
          />
          <span role="columnheader" className="hidden text-right xl:block">
            {t("table.skips")}
          </span>
        </div>
        <div role="rowgroup">
          {shown.map((row, index) => (
            <Row
              key={`${row.item.position}-${row.item.track.id}`}
              row={row}
              selected={selection.isSelected(index)}
              rowProps={selection.rowProps(index)}
              skipOnlySource={skipOnlySource}
              skipIncludeHistory={skipIncludeHistory}
              contextSince={contextSince}
            />
          ))}
        </div>
      </div>
      <InfiniteSentinel
        hasMore={rows.length > limit}
        loading={false}
        onVisible={() => setLimit((l) => Math.min(rows.length, l + STEP))}
      />
    </>
  );
}

function Row({
  row,
  selected,
  rowProps,
  skipOnlySource,
  skipIncludeHistory,
  contextSince,
}: {
  row: EvaluatedTrack;
  selected: boolean;
  rowProps: ReturnType<ReturnType<typeof useTrackSelection>["rowProps"]>;
  skipOnlySource: boolean;
  skipIncludeHistory: boolean;
  contextSince: string | null;
}) {
  const { t } = useTranslation("cleanup");
  const { item, reasons } = row;
  const { track } = item;
  const skip = skipNumbers(item, skipOnlySource, skipIncludeHistory);
  const sourceKnown = item.sourcePlays + item.otherPlays > 0;
  const hint = likedElsewhereHint();
  const added = item.addedAt ? new Date(item.addedAt) : null;
  const last = item.lastPlayedAt ? new Date(item.lastPlayedAt) : null;
  return (
    <div
      role="row"
      {...rowProps}
      className={cn(GRID, selectableRowClass(selected), "px-2 py-1.5")}
    >
      <span
        role="gridcell"
        className="tabular text-muted-foreground text-right text-sm"
      >
        {item.position + 1}
      </span>
      <span role="gridcell">
        <PlayCover
          trackId={track.id}
          trackName={track.name}
          images={imageFromUrl(track.album.image)}
          size={40}
        />
      </span>
      <span role="gridcell" className="min-w-0">
        {/* new tab: selection and filters of the cleanup stay */}
        <span className="block truncate font-medium">
          <Link
            to={`/song/${encodeURIComponent(track.id)}`}
            target="_blank"
            rel="noreferrer"
            className="hover:underline"
            title={t("table.openSong", { name: track.name })}
          >
            {track.name}
          </Link>
        </span>
        <span
          className="text-muted-foreground block truncate text-sm"
          title={joinNames(track.artists)}
        >
          {joinNames(track.artists)}
          {last === null ? (
            ""
          ) : (
            <span className="md:hidden"> – {relativeTime(last)}</span>
          )}
        </span>
        {sourceKnown && (
          <span
            className="tabular text-muted-foreground block truncate text-xs"
            title={
              contextSince
                ? t("table.sourcePlaysSince", {
                    date: DateFormatter.dayMonthYear(new Date(contextSince)),
                    here: item.sourcePlays,
                    other: item.otherPlays,
                  })
                : t("table.sourcePlays", {
                    here: item.sourcePlays,
                    other: item.otherPlays,
                  })
            }
          >
            {t("table.hereElsewhere", {
              here: formatNumber(item.sourcePlays),
              other: formatNumber(item.otherPlays),
            })}
          </span>
        )}
        {(reasons.length > 0 || row.elsewhereNote) && (
          <span className="mt-1 flex flex-wrap gap-1">
            {reasons.map((r) => (
              <Chip
                key={r.kind}
                title={r.kind === "likedElsewhere" ? hint : undefined}
              >
                {r.label}
              </Chip>
            ))}
            {row.elsewhereNote && (
              <Chip tone="elsewhere" title={hint}>
                <ArrowRightLeft className="size-3" aria-hidden />{" "}
                {likedElsewhereLabel(item)}
              </Chip>
            )}
            {row.protected && (
              <Chip tone="protect">
                <ShieldCheck className="size-3" aria-hidden />{" "}
                {t("table.protected")}
              </Chip>
            )}
          </span>
        )}
      </span>
      <span
        role="gridcell"
        className="text-muted-foreground tabular hidden text-sm md:block"
      >
        {added ? (
          <time dateTime={item.addedAt!}>
            {DateFormatter.dayMonthYear(added)}
          </time>
        ) : (
          "–"
        )}
      </span>
      <span role="gridcell" className="text-right">
        <span className="tabular block text-sm font-medium">
          {formatNumber(item.plays)}
        </span>
        <span
          className="tabular text-muted-foreground hidden text-xs whitespace-nowrap sm:block"
          title={t("table.playsSinceAdded")}
        >
          {t("table.playsSinceAddedShort", {
            n: formatNumber(item.playsSinceAdded),
          })}
        </span>
      </span>
      <span
        role="gridcell"
        className="text-muted-foreground hidden text-sm md:block"
      >
        {last ? (
          <time
            dateTime={item.lastPlayedAt!}
            title={DateFormatter.dateTime(last)}
          >
            {relativeTime(last)}
          </time>
        ) : (
          t("table.never")
        )}
      </span>
      <span
        role="gridcell"
        className="tabular text-muted-foreground hidden text-right text-sm xl:block"
      >
        {skip.events > 0 ? (
          <span
            title={t(
              skipIncludeHistory ? "table.skipTitleHistory" : "table.skipTitle",
              { skips: skip.skips, events: skip.events },
            )}
          >
            {t("table.skipCount", { skips: skip.skips, events: skip.events })}
          </span>
        ) : (
          "–"
        )}
      </span>
    </div>
  );
}
