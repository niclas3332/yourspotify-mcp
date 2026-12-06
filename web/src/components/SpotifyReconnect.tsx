import { PlugZap } from "lucide-react";
import { useTranslation } from "react-i18next";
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
  const { t } = useTranslation("components");
  const location = useLocation();
  const code = error instanceof ApiError ? error.code : "";
  const scopes =
    missingScopes && missingScopes.length > 0 ? missingScopes : null;
  const detail =
    text ??
    (code === "SPOTIFY_RELOGIN"
      ? t("spotifyReconnect.detailRelogin")
      : t("spotifyReconnect.detailMissingScopes"));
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
        <p className="font-semibold">{t("spotifyReconnect.title")}</p>
        <p className="text-muted-foreground mt-0.5 max-w-prose">
          {t("spotifyReconnect.returnHint", { detail })}
        </p>
        {scopeText && (
          <p className="text-muted-foreground mt-1 text-xs break-words">
            {t("spotifyReconnect.missingScopes", { scopes: scopeText })}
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
          {t("spotifyReconnect.title")}
        </Button>
      </div>
    </div>
  );
}
