import { Fragment, type ReactNode } from "react";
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
            {fallbackName || "Unbekannter Song"}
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
  return (
    <Table
      label="Gemessene Skips pro Song"
      head={
        <>
          <th scope="col" className={cn(th, "w-8 text-right")}>
            <span className="sr-only">Platz</span>
          </th>
          <th scope="col" className={cn(th, "w-[38%]")}>
            Song
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            Wiedergaben
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            Skips
          </th>
          <th scope="col" className={cn(th, "w-36 text-right")}>
            Skip-Quote
          </th>
          <th scope="col" className={cn(th, "hidden w-52 lg:table-cell")}>
            Ø gehört
          </th>
          <th scope="col" className={cn(th, "hidden w-36 md:table-cell")}>
            Zuletzt übersprungen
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
                    title={`Übersprungen/Wiedergaben je Quelle: ${formatSourceSkips(s.sources)}`}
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
              label={`Skip-Quote von „${s.track?.name ?? "Unbekannter Song"}“`}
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
  return (
    <Table
      label="Geschätzte Skips pro Song"
      head={
        <>
          <th scope="col" className={cn(th, "w-8 text-right")}>
            <span className="sr-only">Platz</span>
          </th>
          <th scope="col" className={cn(th, "w-[46%]")}>
            Song
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            Wiedergaben
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            Früh beendet
          </th>
          <th scope="col" className={cn(th, "w-36 text-right")}>
            Quote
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
              label={`Anteil früh beendet von „${s.track?.name ?? "Unbekannter Song"}“`}
            />
          </td>
        </tr>
      ))}
    </Table>
  );
}

/** Skips per song from the Spotify data export (also plays < 30 s), split into chosen vs passive. */
export function HistoryTable({ items }: { items: HistorySkipSong[] }) {
  return (
    <Table
      label="Skips aus dem Datenexport pro Song"
      head={
        <>
          <th scope="col" className={cn(th, "w-8 text-right")}>
            <span className="sr-only">Platz</span>
          </th>
          <th scope="col" className={cn(th, "w-[38%]")}>
            Song
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            Einträge
          </th>
          <th scope="col" className={cn(th, "text-right")}>
            Skips
          </th>
          <th scope="col" className={cn(th, "w-36 text-right")}>
            Skip-Quote
          </th>
          <th scope="col" className={cn(th, "hidden w-40 md:table-cell")}>
            Bewusst gestartet
          </th>
          <th scope="col" className={cn(th, "hidden w-40 md:table-cell")}>
            Beim Runterhören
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
                  bewusst {s.chosenSkips}/{s.chosen} · Runterhören{" "}
                  {s.passiveSkips}/{s.passive}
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
              label={`Skip-Quote im Datenexport von „${s.track?.name ?? s.trackName}“`}
            />
          </td>
          <td
            className={cn(
              td,
              "text-muted-foreground tabular hidden md:table-cell",
            )}
          >
            {s.chosen > 0
              ? `${formatNumber(s.chosenSkips)} von ${formatNumber(s.chosen)} übersprungen`
              : "–"}
          </td>
          <td
            className={cn(
              td,
              "text-muted-foreground tabular hidden md:table-cell",
            )}
          >
            {s.passive > 0
              ? `${formatNumber(s.passiveSkips)} von ${formatNumber(s.passive)} übersprungen`
              : "–"}
          </td>
        </tr>
      ))}
    </Table>
  );
}
