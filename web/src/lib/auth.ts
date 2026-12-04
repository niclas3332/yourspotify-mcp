import { ApiError } from "@/api/client";

/** Spotify errors that need a new Spotify login (no token, or missing scopes). */
export function needsSpotifyReconnect(err: unknown): boolean {
  return (
    err instanceof ApiError &&
    (err.code === "SPOTIFY_RELOGIN" || err.code === "MISSING_SCOPES")
  );
}

/** Spotify login / relogin URL; the server redirects back to `next` afterwards. */
export function spotifyLoginUrl(
  next: string = window.location.pathname + window.location.search,
): string {
  const safeNext = next.startsWith("/") && !next.startsWith("//") ? next : "/";
  return `/api/oauth/spotify?next=${encodeURIComponent(safeNext)}`;
}
