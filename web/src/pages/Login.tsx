import { useEffect, useId, useState } from "react";
import { Navigate, useLocation, useSearchParams } from "react-router";
import { AlertCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { Logo } from "@/components/layout/Logo";
import { useApp } from "@/context/app-context";
import { spotifyLoginUrl } from "@/lib/auth";

const REMEMBER_KEY = "ys-remember-me";

/** Messages for ?error= of the OAuth callback. */
export function loginErrorMessage(code: string): string {
  switch (code) {
    case "access_denied":
      return "Du hast die Anmeldung bei Spotify abgebrochen.";
    case "state":
    case "invalid_state":
    case "STATE_MISMATCH":
      return "Die Anmeldung ist abgelaufen oder wurde in einem anderen Tab gestartet. Versuche es noch einmal.";
    case "registrations_disabled":
    case "REGISTRATIONS_DISABLED":
      return "Neue Konten sind auf diesem Server gerade nicht erlaubt.";
    default:
      return `Die Anmeldung ist fehlgeschlagen (${code}). Versuche es noch einmal.`;
  }
}

// Decorative 24-hour listening profile: one bar per hour.
const PROFILE = [
  6, 3, 2, 1, 1, 2, 5, 14, 22, 18, 15, 17, 24, 20, 16, 19, 26, 34, 41, 47, 44,
  36, 24, 12,
];

export default function Login() {
  const { loaded, user } = useApp();
  const [params] = useSearchParams();
  const location = useLocation();
  const error = params.get("error");
  const from = (location.state as { from?: string } | null)?.from ?? "/";
  const [remember, setRemember] = useState(
    () => localStorage.getItem(REMEMBER_KEY) === "true",
  );
  const checkboxId = useId();

  useEffect(() => {
    document.title = "Anmelden – Your Spotify";
  }, []);

  // "Angemeldet bleiben": go straight to Spotify (not after an error, that would loop).
  useEffect(() => {
    if (
      loaded &&
      !user &&
      !error &&
      localStorage.getItem(REMEMBER_KEY) === "true"
    ) {
      window.location.assign(spotifyLoginUrl(from));
    }
  }, [loaded, user, error, from]);

  if (loaded && user) return <Navigate to={from} replace />;

  const max = Math.max(...PROFILE);

  return (
    <main className="grid min-h-dvh lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
      <section className="flex flex-col justify-between gap-12 px-6 py-8 sm:px-12 lg:py-12">
        <Logo />
        <div className="max-w-xl">
          <h1 className="display text-5xl font-bold sm:text-6xl">
            Was du hörst, Stunde für Stunde.
          </h1>
          <p className="text-muted-foreground mt-5 max-w-md text-lg leading-relaxed">
            Melde dich mit deinem Spotify-Konto an. Ab dann zeichnet dieser
            Server auf, was du hörst, und zeigt dir Tops, Verläufe, Sessions und
            Skips.
          </p>

          {error && (
            <div
              role="alert"
              className="border-bad/40 text-bad mt-6 flex max-w-md items-start gap-2 rounded-lg border px-3 py-2.5 text-sm"
            >
              <AlertCircle className="mt-0.5 size-4 shrink-0" aria-hidden />
              <span>{loginErrorMessage(error)}</span>
            </div>
          )}

          <div className="mt-8 flex flex-col items-start gap-4">
            <Button
              size="lg"
              className="h-12 px-6 text-base font-semibold"
              onClick={() => window.location.assign(spotifyLoginUrl(from))}
            >
              Mit Spotify anmelden
            </Button>
            <div className="flex items-center gap-2">
              <Checkbox
                id={checkboxId}
                checked={remember}
                onCheckedChange={(v) => {
                  const on = v === true;
                  setRemember(on);
                  if (on) localStorage.setItem(REMEMBER_KEY, "true");
                  else localStorage.removeItem(REMEMBER_KEY);
                }}
              />
              <Label
                htmlFor={checkboxId}
                className="text-muted-foreground font-normal"
              >
                Angemeldet bleiben (beim nächsten Besuch direkt zu Spotify)
              </Label>
            </div>
          </div>
        </div>
        <p className="text-muted-foreground text-xs">
          Selbst gehostet. Deine Daten bleiben auf diesem Server.
        </p>
      </section>

      <section
        aria-hidden
        className="bg-sidebar relative hidden overflow-hidden border-l lg:flex lg:items-end lg:px-12 lg:pb-16"
      >
        <div className="w-full">
          <div className="flex h-[52vh] items-end gap-[6px]">
            {PROFILE.map((v, h) => (
              <div
                key={h}
                className="bg-primary animate-in slide-in-from-bottom fade-in fill-mode-both flex-1 rounded-t-[4px]"
                style={{
                  height: `${(v / max) * 100}%`,
                  opacity: 0.35 + (v / max) * 0.65,
                  animationDuration: "700ms",
                  animationDelay: `${h * 25}ms`,
                }}
              />
            ))}
          </div>
          <div className="text-muted-foreground mt-3 flex justify-between text-xs">
            <span>0 Uhr</span>
            <span>6 Uhr</span>
            <span>12 Uhr</span>
            <span>18 Uhr</span>
            <span>23 Uhr</span>
          </div>
        </div>
      </section>
    </main>
  );
}
