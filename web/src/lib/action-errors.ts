// Error toasts for write actions on Spotify playlists (cleanup, backup restore).
import { toast } from "sonner";
import { ApiError } from "@/api/client";
import { errorText } from "@/components/States";
import { needsSpotifyReconnect, spotifyLoginUrl } from "./auth";

/** German text for the error codes of the cleanup/backup routes. */
export function actionErrorText(err: unknown, fallback: string): string {
  const code = err instanceof ApiError ? err.code : "";
  switch (code) {
    case "SPOTIFY_RELOGIN":
      return "Die Verbindung zu Spotify ist abgelaufen. Verbinde Spotify neu.";
    case "MISSING_SCOPES":
      return "Deinem Spotify-Zugang fehlen Rechte für Playlists und Lieblingssongs. Verbinde Spotify neu.";
    case "NOT_WRITABLE":
      return "Diese Playlist darfst du nicht ändern (gelöscht oder gehört jemand anderem).";
    case "ALREADY_UNDONE":
      return "Diese Aktion wurde schon rückgängig gemacht.";
    case "MALFORMED":
      return err instanceof ApiError && err.message && err.message !== code
        ? err.message
        : fallback;
    default:
      return err instanceof ApiError
        ? `${fallback} ${errorText(err)}`
        : fallback;
  }
}

/** Error toast; Spotify login errors get a "Neu verbinden" button. */
export function toastActionError(err: unknown, fallback: string) {
  const text = actionErrorText(err, fallback);
  if (needsSpotifyReconnect(err)) {
    toast.error(text, {
      duration: 15000,
      action: {
        label: "Neu verbinden",
        onClick: () => window.location.assign(spotifyLoginUrl()),
      },
    });
  } else {
    toast.error(text);
  }
}
