import type { SpotifyImage } from "@/api/types";
import { DateFormatter, relativeTime } from "@/lib/date";
import { Panel } from "../Panel";
import { PlayCover } from "../Cover";
import { TrackLink } from "../Links";

export interface FirstLastEntry {
  playedAt: string;
  track: { id: string; name: string };
  images?: SpotifyImage[] | null;
}

interface Props {
  first: FirstLastEntry;
  last: FirstLastEntry;
  /** Show the track name next to the date (artist/album pages). */
  showTrack?: boolean;
}

function Entry({
  label,
  entry,
  showTrack,
}: {
  label: string;
  entry: FirstLastEntry;
  showTrack: boolean;
}) {
  const date = new Date(entry.playedAt);
  return (
    <div className="flex min-w-0 items-center gap-3">
      {showTrack && (
        <PlayCover
          trackId={entry.track.id}
          trackName={entry.track.name}
          images={entry.images}
          size={48}
        />
      )}
      <div className="min-w-0">
        <p className="text-muted-foreground text-xs">{label}</p>
        <p className="tabular font-medium">
          <time dateTime={date.toISOString()}>
            {DateFormatter.dateTime(date)}
          </time>
        </p>
        <p className="text-muted-foreground truncate text-sm">
          {showTrack ? <TrackLink track={entry.track} /> : relativeTime(date)}
        </p>
      </div>
    </div>
  );
}

/** First and last play. The last play is hidden when it is the first one. */
export function FirstLastCard({ first, last, showTrack = true }: Props) {
  const same = first.playedAt === last.playedAt;
  return (
    <Panel title="Zuerst und zuletzt gehört">
      <div className="grid gap-4 sm:grid-cols-2">
        <Entry label="Zum ersten Mal" entry={first} showTrack={showTrack} />
        {same ? (
          <p className="text-muted-foreground self-center text-sm">
            Bisher nur einmal gehört.
          </p>
        ) : (
          <Entry label="Zuletzt" entry={last} showTrack={showTrack} />
        )}
      </div>
    </Panel>
  );
}
