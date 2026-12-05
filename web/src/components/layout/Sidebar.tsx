import { useQuery } from "@tanstack/react-query";
import type { ComponentType, ReactNode } from "react";
import { NavLink, useLocation, useNavigate } from "react-router";
import {
  ArchiveRestore,
  BarChart3,
  CalendarDays,
  Disc3,
  Eraser,
  FastForward,
  Heart,
  Home,
  ListOrdered,
  LogOut,
  Mic2,
  Music2,
  Rewind,
  Search,
  Settings,
  Share2,
  Sparkles,
  Timer,
  Users,
  Waypoints,
  ArrowUpCircle,
  DoorOpen,
} from "lucide-react";
import { toast } from "sonner";
import { getPublicToken } from "@/api/client";
import { api } from "@/api/endpoints";
import { useApp } from "@/context/app-context";
import { buildShareLink } from "@/lib/share";
import { isMacPlatform } from "@/lib/selection";
import { cn } from "@/lib/utils";
import { Logo } from "./Logo";
import { formatVersion } from "@/lib/format";

interface NavItem {
  to: string;
  label: string;
  icon: ComponentType<{ className?: string }>;
  /** Active also for sub paths (settings tabs). */
  prefix?: string;
}

function useNavGroups(): { label: string; items: NavItem[] }[] {
  const { prefs, guest } = useApp();
  const groups: { label: string; items: NavItem[] }[] = [
    {
      label: "Allgemein",
      items: [
        { to: "/", label: "Start", icon: Home },
        // Wrapped pages are private (shared one by one with their own link).
        ...(guest
          ? []
          : [
              {
                to: "/wrapped",
                label: "Wrapped",
                icon: Sparkles,
                prefix: "/wrapped",
              },
            ]),
        { to: "/sessions", label: "Längste Sessions", icon: Timer },
        { to: "/all", label: "Alle Statistiken", icon: BarChart3 },
        { to: "/calendar", label: "Hör-Kalender", icon: CalendarDays },
        { to: "/sources", label: "Hörquellen", icon: Waypoints },
        { to: "/skips", label: "Skips", icon: FastForward },
      ],
    },
    {
      label: "Tops",
      items: [
        { to: "/top/songs", label: "Top-Songs", icon: Music2 },
        { to: "/top/artists", label: "Top-Artists", icon: Mic2 },
        { to: "/top/albums", label: "Top-Alben", icon: Disc3 },
        { to: "/spotify-top", label: "Spotify-Top-Listen", icon: ListOrdered },
        // Superlikes are personal and need a session (not in the guest view).
        ...(guest
          ? []
          : [{ to: "/superlikes", label: "Superlikes", icon: Heart }]),
      ],
    },
    {
      label: "Bibliothek",
      items: [
        // Cleanup and backups change Spotify: owner only (not in the guest or admin view).
        ...(guest
          ? []
          : [
              {
                to: "/cleanup",
                label: "Aufräumen",
                icon: Eraser,
                prefix: "/cleanup",
              },
              {
                to: "/backups",
                label: "Playlist-Backups",
                icon: ArchiveRestore,
                prefix: "/backups",
              },
            ]),
        { to: "/rediscover", label: "Vergessene Favoriten", icon: Rewind },
      ],
    },
  ];
  if (prefs?.allowAffinity && !guest) {
    groups.push({
      label: "Mit anderen",
      items: [
        {
          to: "/collaborative/affinity",
          label: "Affinität",
          icon: Users,
          prefix: "/collaborative",
        },
      ],
    });
  }
  return groups;
}

const itemClass = (active: boolean) =>
  cn(
    "group flex h-9 items-center gap-3 rounded-lg px-3 text-[15px] transition-colors",
    active
      ? "bg-sidebar-accent text-foreground font-semibold"
      : "text-muted-foreground hover:bg-sidebar-accent/70 hover:text-foreground",
  );

function Item({
  active,
  icon: Icon,
  children,
}: {
  active: boolean;
  icon: NavItem["icon"];
  children: ReactNode;
}) {
  return (
    <>
      <Icon
        className={cn("size-[18px] shrink-0", active ? "text-signal" : "")}
      />
      <span className="truncate">{children}</span>
      {active && (
        <span className="bg-primary ml-auto h-4 w-1 rounded-full" aria-hidden />
      )}
    </>
  );
}

interface SidebarProps {
  onNavigate?: () => void;
  onOpenSearch: () => void;
}

export function Sidebar({ onNavigate, onOpenSearch }: SidebarProps) {
  const groups = useNavGroups();
  const location = useLocation();
  const navigate = useNavigate();
  const { user, guest, viewedBy, intervalDetail, leaveGuestView } = useApp();
  const version = useQuery({
    queryKey: ["version"],
    queryFn: api.version,
    staleTime: Infinity,
  });

  const share = async () => {
    const token = guest ? getPublicToken() : user?.publicToken;
    if (!token) {
      toast.error("Es gibt noch keinen öffentlichen Link.", {
        description:
          "Erzeuge ihn unter Einstellungen → Konto → Öffentlicher Link.",
        action: {
          label: "Öffnen",
          onClick: () => navigate("/settings/account"),
        },
      });
      return;
    }
    const link = buildShareLink(location, intervalDetail, token);
    try {
      await navigator.clipboard.writeText(link);
      toast.success("Link zu dieser Seite kopiert", {
        description:
          "Er enthält den gewählten Zeitraum und deinen öffentlichen Token.",
      });
    } catch {
      toast.info("Link zu dieser Seite", {
        description: link,
        duration: 15000,
      });
    }
    onNavigate?.();
  };

  const isActive = (item: NavItem) =>
    item.prefix
      ? location.pathname.startsWith(item.prefix)
      : location.pathname === item.to;

  return (
    <div className="flex h-full flex-col gap-5 px-3 py-5">
      <div className="px-3">
        <Logo />
      </div>

      <button
        type="button"
        onClick={onOpenSearch}
        className="bg-card text-muted-foreground hover:text-foreground mx-1 flex h-10 items-center gap-2.5 rounded-lg border px-3 text-sm transition-colors"
      >
        <Search className="size-4" aria-hidden />
        <span>Suchen</span>
        <kbd className="bg-muted ml-auto rounded px-1.5 py-0.5 font-sans text-[11px]">
          {isMacPlatform() ? "⌘" : "Strg"} K
        </kbd>
      </button>

      <nav
        aria-label="Hauptnavigation"
        className="flex flex-1 flex-col gap-5 overflow-y-auto"
      >
        {groups.map((g) => (
          <div key={g.label} className="grid gap-0.5">
            <p className="text-muted-foreground/80 px-3 pb-1 text-xs font-medium">
              {g.label}
            </p>
            {g.items.map((item) => {
              const active = isActive(item);
              return (
                <NavLink
                  key={item.to}
                  to={item.to}
                  onClick={onNavigate}
                  className={itemClass(active)}
                  aria-current={active ? "page" : undefined}
                >
                  <Item active={active} icon={item.icon}>
                    {item.label}
                  </Item>
                </NavLink>
              );
            })}
          </div>
        ))}

        <div className="grid gap-0.5">
          <p className="text-muted-foreground/80 px-3 pb-1 text-xs font-medium">
            Konto
          </p>
          {!viewedBy && (
            <button
              type="button"
              onClick={() => void share()}
              className={itemClass(false)}
            >
              <Item active={false} icon={Share2}>
                Seite teilen
              </Item>
            </button>
          )}
          {!guest && (
            <NavLink
              to="/settings/account"
              onClick={onNavigate}
              className={itemClass(location.pathname.startsWith("/settings"))}
            >
              <Item
                active={location.pathname.startsWith("/settings")}
                icon={Settings}
              >
                Einstellungen
              </Item>
            </NavLink>
          )}
          {guest ? (
            <button
              type="button"
              onClick={leaveGuestView}
              className={itemClass(false)}
            >
              <Item active={false} icon={DoorOpen}>
                {viewedBy
                  ? "Zurück zu meinem Account"
                  : "Gastansicht verlassen"}
              </Item>
            </button>
          ) : (
            <NavLink
              to="/logout"
              onClick={onNavigate}
              className={itemClass(false)}
            >
              <Item active={false} icon={LogOut}>
                Abmelden
              </Item>
            </NavLink>
          )}
        </div>
      </nav>

      <div className="text-muted-foreground flex items-center justify-between gap-2 px-3 text-xs">
        <span className="truncate">
          {user
            ? `${viewedBy ? "Ansicht: " : guest ? "Gast bei " : ""}${user.username}`
            : ""}
        </span>
        {version.data && (
          <span
            className="flex shrink-0 items-center gap-1"
            title={version.data.version}
          >
            {formatVersion(version.data.version)}
            {version.data.update && (
              <ArrowUpCircle
                className="text-signal size-4"
                aria-label="Eine neue Version ist verfügbar"
              />
            )}
          </span>
        )}
      </div>
    </div>
  );
}
