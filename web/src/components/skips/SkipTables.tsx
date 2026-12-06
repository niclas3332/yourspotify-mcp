import { Fragment, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import type {
  EstimatedSkip,
  HistorySkipSong,
  LightAlbum,
  LightArtist,
  LightTrack,
  SkipSong,
} from "@/api/types";
import { Cover, PlayCover } from "@/components/Cover";
import { ArtistLink, TrackLink } from "@/components/Links";
import { relativeTime, DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { formatListened } from "@/lib/skips";
import { formatSourceSkips, sourceDetailHref, sourceName } from "@/lib/sources";
import { cn } from "@/lib/utils";
import { RateMeter } from "./RateMeter";

const th =
  "text-muted-foreground px-2 pb-2 text-left text-xs font-medium whitespace-nowrap";
const td = "px-2 py-2 align-middle";

function SongCell({
  track,
  album,
  artist,
  fallbackName,
  fallbackArtist,
  extra,
}: {
  track: LightTrack | null;
  album: LightAlbum | null;
  artist: LightArtist | null;
  /** shown when the song is not in the catalogue (data export) */
  fallbackName?: string;
  fallbackArtist?: string;
  /** small extra line under the artist */
  extra?: ReactNode;
}) {
  const { t } = useTranslation("skips");
  return (
    <div className="flex min-w-0 items-center gap-3">
      {track ? (
        <PlayCover
          trackId={track.id}
          trackName={track.name}
          images={album?.images}
          size={40}
        />
      ) : (
        <Cover images={album?.images} size={40} kind="album" />
      )}
      <div className="min-w-0">
        {track ? (
          <span className="block truncate font-medium">
            <TrackLink track={track} />
          </span>
        ) : (
          <span
            className={cn(
              "block truncate font-medium",
              !fallbackName && "text-muted-foreground",
            )}
          >
            {fallbackName || t("table.unknownSong")}
          </span>
        )}
        {artist ? (
          <span className="text-muted-foreground block truncate text-[13px]">
            <ArtistLink artist={artist} />
          </span>
        ) : (
          fallbackArtist && (
            <span className="text-muted-foreground block truncate text-[13px]">
              {fallbackArtist}
            </span>
          )
        )}
        {extra}
      </div>
    </div>
  );
}

function Table({
  label,
  head,
  children,
}: {
  label: string;
  head: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="-mx-2 overflow-x-auto">
      <table
        className="w-full min-w-[34rem] table-fixed border-collapse text-sm"
        aria-label={label}
      >
        <thead>
          <tr>{head}</tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  );
}

const rowClass = "hover:bg-accent/60 border-t transition-colors";

/** Measured skips per song (skip tracker). */
export function MeasuredTable({ songs }: { songs: SkipSong[] }) {
  const { t } = useTranslation("skips");
  return (
    <Table
      label={t("table.measuredLabel")}
      head={
        <>
          <th scope="col" className={cn(th, "w-8 text-right")}>
            <span className="sr-only">{t("table.rank")}</span>
          </th>
          <th scope="col" className={cn(th, "w-[38%]")}>
            {t("table.song")}
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            {t("table.plays")}
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            {t("table.skips")}
          </th>
          <th scope="col" className={cn(th, "w-36 text-right")}>
            {t("table.skipRate")}
          </th>
          <th scope="col" className={cn(th, "hidden w-52 lg:table-cell")}>
            {t("table.avgListened")}
          </th>
          <th scope="col" className={cn(th, "hidden w-36 md:table-cell")}>
            {t("table.lastSkipped")}
          </th>
        </>
      }
    >
      {songs.map((s, i) => (
        <tr key={s.track?.id ?? `row-${i}`} className={rowClass}>
          <td className={cn(td, "text-muted-foreground tabular text-right")}>
            {i + 1}
          </td>
          <td className={td}>
            <SongCell
              track={s.track}
              album={s.album}
              artist={s.artist}
              extra={
                s.sources &&
                formatSourceSkips(s.sources) && (
                  <span
                    className="text-muted-foreground block truncate text-xs"
                    title={t("table.perSource", {
                      sources: formatSourceSkips(s.sources),
                    })}
                  >
                    {s.sources
                      .filter((src) => src.events > 0)
                      .map((src, j) => (
                        <Fragment key={`${src.uri}-${j}`}>
                          {j > 0 && " · "}
                          <Link
                            to={sourceDetailHref(src.uri)}
                            className="hover:text-foreground hover:underline"
                          >
                            {sourceName(src)} {src.skips}/{src.events}
                          </Link>
                        </Fragment>
                      ))}
                  </span>
                )
              }
            />
          </td>
          <td className={cn(td, "tabular text-right")}>
            {formatNumber(s.plays)}
          </td>
          <td className={cn(td, "tabular text-right")}>
            {formatNumber(s.skips)}
          </td>
          <td className={td}>
            <RateMeter
              rate={s.skipRate}
              label={t("table.rateOf", {
                name: s.track?.name ?? t("table.unknownSong"),
              })}
            />
          </td>
          <td
            className={cn(
              td,
              "text-muted-foreground tabular hidden lg:table-cell",
            )}
          >
            {formatListened(
              s.avgListenedMs,
              s.track?.duration_ms ?? 0,
              s.avgListenedRatio,
            )}
          </td>
          <td className={cn(td, "text-muted-foreground hidden md:table-cell")}>
            {s.lastSkippedAt ? (
              <time
                dateTime={s.lastSkippedAt}
                title={DateFormatter.dateTime(new Date(s.lastSkippedAt))}
              >
                {relativeTime(new Date(s.lastSkippedAt))}
              </time>
            ) : (
              "–"
            )}
          </td>
        </tr>
      ))}
    </Table>
  );
}

/** Songs that often ended early, estimated from gaps in the history. */
export function EstimatedTable({ items }: { items: EstimatedSkip[] }) {
  const { t } = useTranslation("skips");
  return (
    <Table
      label={t("table.estimatedLabel")}
      head={
        <>
          <th scope="col" className={cn(th, "w-8 text-right")}>
            <span className="sr-only">{t("table.rank")}</span>
          </th>
          <th scope="col" className={cn(th, "w-[46%]")}>
            {t("table.song")}
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            {t("table.plays")}
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            {t("table.earlyEnds")}
          </th>
          <th scope="col" className={cn(th, "w-36 text-right")}>
            {t("table.share")}
          </th>
        </>
      }
    >
      {items.map((s, i) => (
        <tr key={s.track?.id ?? `row-${i}`} className={rowClass}>
          <td className={cn(td, "text-muted-foreground tabular text-right")}>
            {i + 1}
          </td>
          <td className={td}>
            <SongCell track={s.track} album={s.album} artist={s.artist} />
          </td>
          <td className={cn(td, "tabular text-right")}>
            {formatNumber(s.plays)}
          </td>
          <td className={cn(td, "tabular text-right")}>
            {formatNumber(s.earlyEnds)}
          </td>
          <td className={td}>
            <RateMeter
              rate={s.rate}
              label={t("table.earlyRateOf", {
                name: s.track?.name ?? t("table.unknownSong"),
              })}
            />
          </td>
        </tr>
      ))}
    </Table>
  );
}

/** Skips per song from the Spotify data export (also plays < 30 s), split into chosen vs passive. */
export function HistoryTable({ items }: { items: HistorySkipSong[] }) {
  const { t } = useTranslation("skips");
  return (
    <Table
      label={t("table.historyLabel")}
      head={
        <>
          <th scope="col" className={cn(th, "w-8 text-right")}>
            <span className="sr-only">{t("table.rank")}</span>
          </th>
          <th scope="col" className={cn(th, "w-[38%]")}>
            {t("table.song")}
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            {t("table.entries")}
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            {t("table.skips")}
          </th>
          <th scope="col" className={cn(th, "w-36 text-right")}>
            {t("table.skipRate")}
          </th>
          <th scope="col" className={cn(th, "hidden w-40 md:table-cell")}>
            {t("history.chosen")}
          </th>
          <th scope="col" className={cn(th, "hidden w-40 md:table-cell")}>
            {t("history.passive")}
          </th>
        </>
      }
    >
      {items.map((s, i) => (
        <tr key={s.trackId || `row-${i}`} className={rowClass}>
          <td className={cn(td, "text-muted-foreground tabular text-right")}>
            {i + 1}
          </td>
          <td className={td}>
            <SongCell
              track={s.track}
              album={s.album}
              artist={s.artist}
              fallbackName={s.trackName}
              fallbackArtist={s.artistName}
              extra={
                <span className="text-muted-foreground block truncate text-xs md:hidden">
                  {t("table.compactSplit", {
                    chosenSkips: s.chosenSkips,
                    chosen: s.chosen,
                    passiveSkips: s.passiveSkips,
                    passive: s.passive,
                  })}
                </span>
              }
            />
          </td>
          <td className={cn(td, "tabular text-right")}>
            {formatNumber(s.entries)}
          </td>
          <td className={cn(td, "tabular text-right")}>
            {formatNumber(s.skips)}
          </td>
          <td className={td}>
            <RateMeter
              rate={s.skipRate}
              label={t("table.historyRateOf", {
                name: s.track?.name ?? s.trackName,
              })}
            />
          </td>
          <td
            className={cn(
              td,
              "text-muted-foreground tabular hidden md:table-cell",
            )}
          >
            {s.chosen > 0
              ? t("table.skippedOf", {
                  skips: formatNumber(s.chosenSkips),
                  total: formatNumber(s.chosen),
                })
              : "–"}
          </td>
          <td
            className={cn(
              td,
              "text-muted-foreground tabular hidden md:table-cell",
            )}
          >
            {s.passive > 0
              ? t("table.skippedOf", {
                  skips: formatNumber(s.passiveSkips),
                  total: formatNumber(s.passive),
                })
              : "–"}
          </td>
        </tr>
      ))}
    </Table>
  );
}
