import { Fragment } from "react";
import { Link } from "react-router";
import { cn } from "@/lib/utils";

const linkClass =
  "hover:underline underline-offset-4 decoration-1 focus-visible:underline";

export function TrackLink({
  track,
  className,
}: {
  track: { id: string; name: string };
  className?: string;
}) {
  return (
    <Link
      to={`/song/${track.id}`}
      className={cn(linkClass, className)}
      title={track.name}
    >
      {track.name}
    </Link>
  );
}

export function AlbumLink({
  album,
  className,
}: {
  album: { id: string; name: string };
  className?: string;
}) {
  return (
    <Link
      to={`/album/${album.id}`}
      className={cn(linkClass, className)}
      title={album.name}
    >
      {album.name}
    </Link>
  );
}

export function ArtistLink({
  artist,
  className,
}: {
  artist: { id: string; name: string };
  className?: string;
}) {
  return (
    <Link
      to={`/artist/${artist.id}`}
      className={cn(linkClass, className)}
      title={artist.name}
    >
      {artist.name}
    </Link>
  );
}

export function ArtistLinks({
  artists,
  className,
}: {
  artists: { id: string; name: string }[];
  className?: string;
}) {
  return (
    <span className={className}>
      {artists.map((a, i) => (
        <Fragment key={a.id}>
          <ArtistLink artist={a} />
          {i < artists.length - 1 && ", "}
        </Fragment>
      ))}
    </span>
  );
}
