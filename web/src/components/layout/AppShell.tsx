import { useEffect, useState, type ReactNode } from "react";
import { Navigate, useLocation, useNavigate } from "react-router";
import { Eye, Menu, PlugZap, Search, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/components/ui/sheet";
import { useApp } from "@/context/app-context";
import { spotifyLoginUrl } from "@/lib/auth";
import { Spinner } from "../States";
import { SearchDialog, type SearchPick } from "../SearchDialog";
import { Logo } from "./Logo";
import { Sidebar } from "./Sidebar";

/** Layout of all logged-in pages: sidebar (sheet on mobile), banners, content. */
export function AppShell({ children }: { children: ReactNode }) {
  const [mobileOpen, setMobileOpen] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const navigate = useNavigate();
  const location = useLocation();

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setSearchOpen(true);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // Scroll to top on page change.
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [location.pathname]);

  const onPick = (pick: SearchPick) => {
    setMobileOpen(false);
    if (pick.kind === "track") navigate(`/song/${pick.item.id}`);
    else if (pick.kind === "artist") navigate(`/artist/${pick.item.id}`);
    else navigate(`/album/${pick.item.id}`);
  };

  return (
    <div className="min-h-dvh lg:grid lg:grid-cols-[16.5rem_minmax(0,1fr)]">
      <a
        href="#main"
        className="bg-primary text-primary-foreground sr-only z-50 rounded-md px-3 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
      >
        Zum Inhalt springen
      </a>
      <aside className="bg-sidebar border-sidebar-border sticky top-0 hidden h-dvh border-r lg:block">
        <Sidebar onOpenSearch={() => setSearchOpen(true)} />
      </aside>

      <div className="bg-background/90 sticky top-0 z-30 flex h-14 items-center justify-between border-b px-3 backdrop-blur lg:hidden">
        <Button
          variant="ghost"
          size="icon"
          onClick={() => setMobileOpen(true)}
          aria-label="Navigation öffnen"
        >
          <Menu className="size-5" />
        </Button>
        <Logo />
        <Button
          variant="ghost"
          size="icon"
          onClick={() => setSearchOpen(true)}
          aria-label="Suchen"
        >
          <Search className="size-5" />
        </Button>
      </div>
      <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
        <SheetContent side="left" className="bg-sidebar w-[18rem] p-0">
          <SheetTitle className="sr-only">Navigation</SheetTitle>
          <SheetDescription className="sr-only">
            Seiten von Your Spotify
          </SheetDescription>
          <Sidebar
            onNavigate={() => setMobileOpen(false)}
            onOpenSearch={() => setSearchOpen(true)}
          />
        </SheetContent>
      </Sheet>

      <div className="min-w-0">
        <GuestBanner />
        <ReconnectBanner />
        <main
          id="main"
          className="mx-auto w-full max-w-[1440px] px-4 pt-6 pb-16 sm:px-6 lg:px-10 lg:pt-10"
        >
          {children}
        </main>
      </div>

      <SearchDialog
        open={searchOpen}
        onOpenChange={setSearchOpen}
        onPick={onPick}
      />
    </div>
  );
}

/** Renders children only for a logged-in user or guest; otherwise → /login. */
export function RequireUser({ children }: { children: ReactNode }) {
  const { loaded, user } = useApp();
  const location = useLocation();
  if (!loaded) {
    return (
      <div className="flex min-h-dvh items-center justify-center">
        <Spinner label="Your Spotify wird geladen …" />
      </div>
    );
  }
  if (!user)
    return (
      <Navigate
        to="/login"
        replace
        state={{ from: location.pathname + location.search }}
      />
    );
  return <>{children}</>;
}

/** Pages that guests must not see (settings, affinity). */
export function RequireOwner({ children }: { children: ReactNode }) {
  const { guest } = useApp();
  if (guest) return <Navigate to="/" replace />;
  return <>{children}</>;
}

function GuestBanner() {
  const { guest, user, viewedBy, leaveGuestView } = useApp();
  if (!guest || !user) return null;
  return (
    <div className="bg-signal-soft border-b">
      <div className="mx-auto flex max-w-[1440px] flex-wrap items-center gap-x-4 gap-y-2 px-4 py-2.5 text-sm sm:px-6 lg:px-10">
        <Eye className="text-signal size-4 shrink-0" aria-hidden />
        <p className="min-w-0 flex-1">
          {viewedBy ? (
            <>
              Du siehst den Account von <strong>{user.username}</strong> als
              Admin. Änderungen sind nicht möglich.
            </>
          ) : (
            <>
              Du siehst die Statistiken von <strong>{user.username}</strong> als
              Gast. Änderungen sind nicht möglich.
            </>
          )}
        </p>
        <Button
          size="sm"
          variant="outline"
          className="h-8"
          onClick={leaveGuestView}
        >
          {viewedBy ? "Zurück zu meinem Account" : "Gastansicht verlassen"}
        </Button>
      </div>
    </div>
  );
}

const DISMISS_KEY = "ys-reconnect-dismissed";

function ReconnectBanner() {
  const { guest, user } = useApp();
  const missing = user?.missingScopes ?? [];
  const noToken = user?.hasSpotifyToken === false;
  const signature = noToken ? "no-token" : [...missing].sort().join(" ");
  const [dismissed, setDismissed] = useState(() => {
    try {
      return localStorage.getItem(DISMISS_KEY);
    } catch {
      return null;
    }
  });

  if (
    guest ||
    !user ||
    (!noToken && missing.length === 0) ||
    dismissed === signature
  )
    return null;

  const dismiss = () => {
    try {
      localStorage.setItem(DISMISS_KEY, signature);
    } catch {
      // ignore
    }
    setDismissed(signature);
  };

  return (
    <div
      role="region"
      aria-label="Spotify neu verbinden"
      className="bg-card border-b"
    >
      <div className="mx-auto flex max-w-[1440px] items-start gap-3 px-4 py-3 sm:px-6 lg:px-10">
        <PlugZap className="text-signal mt-0.5 size-5 shrink-0" aria-hidden />
        <div className="min-w-0 flex-1 text-sm">
          <p className="font-semibold">Spotify neu verbinden</p>
          <p className="text-muted-foreground mt-0.5 max-w-prose">
            {noToken
              ? "Die Verbindung zu deinem Spotify-Konto fehlt. Ohne sie werden keine neuen Songs aufgezeichnet, und Skip-Tracker, Playlists und Lieblingssongs funktionieren nicht."
              : "Neue Funktionen wie der Skip-Tracker, Playlists und Lieblingssongs brauchen zusätzliche Spotify-Berechtigungen. Verbinde dein Konto einmal neu, um sie freizugeben."}
          </p>
          <Button
            size="sm"
            className="mt-2.5 h-8"
            onClick={() => window.location.assign(spotifyLoginUrl())}
          >
            Spotify neu verbinden
          </Button>
        </div>
        <Button
          variant="ghost"
          size="icon"
          className="size-8 shrink-0"
          onClick={dismiss}
          aria-label="Hinweis ausblenden"
        >
          <X className="size-4" />
        </Button>
      </div>
    </div>
  );
}
