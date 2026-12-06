import { useCallback } from "react";
import { toast } from "sonner";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import i18n from "@/i18n";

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
        text: i18n.t("common:spotifyErrors.noActiveDevice"),
      };
    case "PREMIUM_REQUIRED":
      return {
        level: "error",
        text: i18n.t("common:spotifyErrors.premiumRequired"),
      };
    case "NOT_PLAYABLE":
      return {
        level: "error",
        text: i18n.t("common:spotifyErrors.notPlayable"),
      };
    case "SPOTIFY_RELOGIN":
      return {
        level: "error",
        text: i18n.t("common:spotifyErrors.relogin"),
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
          trackName
            ? i18n.t("common:play.playingTrack", { name: trackName })
            : i18n.t("common:play.playing"),
        );
      } catch (err) {
        const msg = spotifyErrorMessage(err, i18n.t("common:play.failed"));
        if (msg.level === "info") toast.info(msg.text);
        else toast.error(msg.text);
      }
    },
    [],
  );
}
