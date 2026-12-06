// Error toasts for write actions on Spotify playlists (cleanup, backup restore).
import { toast } from "sonner";
import { ApiError } from "@/api/client";
import { errorText } from "@/components/States";
import i18n from "@/i18n";
import { needsSpotifyReconnect, spotifyLoginUrl } from "./auth";

/** German text for the error codes of the cleanup/backup routes. */
export function actionErrorText(err: unknown, fallback: string): string {
  const code = err instanceof ApiError ? err.code : "";
  switch (code) {
    case "SPOTIFY_RELOGIN":
      return i18n.t("common:actionErrors.spotifyRelogin");
    case "MISSING_SCOPES":
      return i18n.t("common:actionErrors.missingScopes");
    case "NOT_WRITABLE":
      return i18n.t("common:actionErrors.notWritable");
    case "ALREADY_UNDONE":
      return i18n.t("common:actionErrors.alreadyUndone");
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
        label: i18n.t("common:actionErrors.reconnect"),
        onClick: () => window.location.assign(spotifyLoginUrl()),
      },
    });
  } else {
    toast.error(text);
  }
}
