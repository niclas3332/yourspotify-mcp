import { PlugZap } from "lucide-react";
import { useLocation } from "react-router";
import { ApiError } from "@/api/client";
import { Button } from "@/components/ui/button";
import { spotifyLoginUrl } from "@/lib/auth";
import { cn } from "@/lib/utils";

/**
 * Call to action "Spotify neu verbinden" for SPOTIFY_RELOGIN / MISSING_SCOPES
 * (same look as the reconnect banner in AppShell). Returns to the current page.
 */
export function SpotifyReconnect({
  error,
  missingScopes,
  text,
  className,
}: {
  error?: unknown;
  missingScopes?: string[];
  text?: string;
  className?: string;
}) {
  const location = useLocation();
  const code = error instanceof ApiError ? error.code : "";
  const scopes =
    missingScopes && missingScopes.length > 0 ? missingScopes : null;
  const detail =
    text ??
    (code === "SPOTIFY_RELOGIN"
      ? "Die Verbindung zu deinem Spotify-Konto ist abgelaufen oder fehlt."
      : "Deinem Spotify-Zugang fehlen Rechte für Playlists und Lieblingssongs.");
  const scopeText =
    scopes?.join(", ") ??
    (code === "MISSING_SCOPES" && error instanceof ApiError
      ? error.message
      : "");

  return (
    <div
      role="alert"
      className={cn(
        "bg-card flex items-start gap-3 rounded-xl border px-5 py-4",
        className,
      )}
    >
      <PlugZap className="text-signal mt-0.5 size-5 shrink-0" aria-hidden />
      <div className="min-w-0 flex-1 text-sm">
        <p className="font-semibold">Spotify neu verbinden</p>
        <p className="text-muted-foreground mt-0.5 max-w-prose">
          {detail} Verbinde dein Konto einmal neu, danach kommst du hierher
          zurück.
        </p>
        {scopeText && (
          <p className="text-muted-foreground mt-1 text-xs break-words">
            Fehlende Rechte: {scopeText}
          </p>
        )}
        <Button
          size="sm"
          className="mt-2.5 h-8"
          onClick={() =>
            window.location.assign(
              spotifyLoginUrl(location.pathname + location.search),
            )
          }
        >
          Spotify neu verbinden
        </Button>
      </div>
    </div>
  );
}
