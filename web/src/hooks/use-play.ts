import { useCallback } from "react";
import { toast } from "sonner";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";

/** Toast text for Spotify errors of play/playlist calls. */
export function spotifyErrorMessage(
  err: unknown,
  fallback: string,
): { level: "info" | "error"; text: string } {
  const code = err instanceof ApiError ? err.code : "";
  switch (code) {
    case "NO_ACTIVE_DEVICE":
      return {
        level: "info",
        text: "Kein aktives Spotify-Gerät gefunden. Starte Spotify auf einem Gerät und versuche es erneut.",
      };
    case "PREMIUM_REQUIRED":
      return {
        level: "error",
        text: "Zum Abspielen aus dieser App brauchst du Spotify Premium.",
      };
    case "NOT_PLAYABLE":
      return {
        level: "error",
        text: "Der Song ist im Land deines Spotify-Accounts nicht verfügbar.",
      };
    case "SPOTIFY_RELOGIN":
      return {
        level: "error",
        text: "Die Verbindung zu Spotify ist abgelaufen. Melde dich unter Einstellungen → Konto neu bei Spotify an.",
      };
    default:
      return { level: "error", text: fallback };
  }
}

/** Starts a track (or an artist) on the user's active Spotify device (POST /api/spotify/play). */
export function usePlay() {
  return useCallback(
    async (
      trackId: string,
      trackName?: string,
      type: "track" | "artist" = "track",
    ) => {
      try {
        await api.play(trackId, type);
        toast.success(
          trackName ? `„${trackName}“ wird abgespielt` : "Wird abgespielt",
        );
      } catch (err) {
        const msg = spotifyErrorMessage(
          err,
          "Der Song konnte nicht abgespielt werden.",
        );
        if (msg.level === "info") toast.info(msg.text);
        else toast.error(msg.text);
      }
    },
    [],
  );
}
