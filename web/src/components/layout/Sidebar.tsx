import { useQuery } from "@tanstack/react-query";
import { useState, type ComponentType, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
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
import { ReleaseNotesDialog } from "@/components/ReleaseNotesDialog";

interface NavItem {
  to: string;
  label: string;
  icon: ComponentType<{ className?: string }>;
  /** Active also for sub paths (settings tabs). */
  prefix?: string;
}

function useNavGroups(): { label: string; items: NavItem[] }[] {
  const { t } = useTranslation("layout");
  const { prefs, guest } = useApp();
  const groups: { label: string; items: NavItem[] }[] = [
    {
      label: t("sidebar.groups.general"),
      items: [
        { to: "/", label: t("sidebar.items.home"), icon: Home },
        // Wrapped pages are private (shared one by one with their own link).
        ...(guest
          ? []
          : [
              {
                to: "/wrapped",
                label: t("sidebar.items.wrapped"),
                icon: Sparkles,
                prefix: "/wrapped",
              },
            ]),
        {
          to: "/sessions",
          label: t("sidebar.items.sessions"),
          icon: Timer,
        },
        { to: "/all", label: t("sidebar.items.allStats"), icon: BarChart3 },
        {
          to: "/calendar",
          label: t("sidebar.items.calendar"),
          icon: CalendarDays,
        },
        { to: "/sources", label: t("sidebar.items.sources"), icon: Waypoints },
        { to: "/skips", label: t("sidebar.items.skips"), icon: FastForward },
      ],
    },
    {
      label: t("sidebar.groups.tops"),
      items: [
        { to: "/top/songs", label: t("sidebar.items.topSongs"), icon: Music2 },
        {
          to: "/top/artists",
          label: t("sidebar.items.topArtists"),
          icon: Mic2,
        },
        {
          to: "/top/albums",
          label: t("sidebar.items.topAlbums"),
          icon: Disc3,
        },
        {
          to: "/spotify-top",
          label: t("sidebar.items.spotifyTop"),
          icon: ListOrdered,
        },
        // Superlikes are personal and need a session (not in the guest view).
        ...(guest
          ? []
          : [
              {
                to: "/superlikes",
                label: t("sidebar.items.superlikes"),
                icon: Heart,
              },
            ]),
      ],
    },
    {
      label: t("sidebar.groups.library"),
      items: [
        // Cleanup and backups change Spotify: owner only (not in the guest or admin view).
        ...(guest
          ? []
          : [
              {
                to: "/cleanup",
                label: t("sidebar.items.cleanup"),
                icon: Eraser,
                prefix: "/cleanup",
              },
              {
                to: "/backups",
                label: t("sidebar.items.backups"),
                icon: ArchiveRestore,
                prefix: "/backups",
              },
            ]),
        {
          to: "/rediscover",
          label: t("sidebar.items.rediscover"),
          icon: Rewind,
        },
      ],
    },
  ];
  if (prefs?.allowAffinity && !guest) {
    groups.push({
      label: t("sidebar.groups.others"),
      items: [
        {
          to: "/collaborative/affinity",
          label: t("sidebar.items.affinity"),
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
  const { t } = useTranslation("layout");
  const groups = useNavGroups();
  const location = useLocation();
  const navigate = useNavigate();
  const { user, guest, viewedBy, intervalDetail, leaveGuestView } = useApp();
  const version = useQuery({
    queryKey: ["version"],
    queryFn: api.version,
    staleTime: Infinity,
  });
  const [notesOpen, setNotesOpen] = useState(false);

  const share = async () => {
    const token = guest ? getPublicToken() : user?.publicToken;
    if (!token) {
      toast.error(t("sidebar.share.noLink"), {
        description: t("sidebar.share.noLinkHint"),
        action: {
          label: t("sidebar.share.open"),
          onClick: () => navigate("/settings/account"),
        },
      });
      return;
    }
    const link = buildShareLink(location, intervalDetail, token);
    try {
      await navigator.clipboard.writeText(link);
      toast.success(t("sidebar.share.copied"), {
        description: t("sidebar.share.copiedHint"),
      });
    } catch {
      toast.info(t("sidebar.share.link"), {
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
        <span>{t("common:actions.search")}</span>
        <kbd className="bg-muted ml-auto rounded px-1.5 py-0.5 font-sans text-[11px]">
          {isMacPlatform() ? "⌘" : t("common:keys.ctrl")} K
        </kbd>
      </button>

      <nav
        aria-label={t("sidebar.mainNavigation")}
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
            {t("sidebar.account")}
          </p>
          {!viewedBy && (
            <button
              type="button"
              onClick={() => void share()}
              className={itemClass(false)}
            >
              <Item active={false} icon={Share2}>
                {t("sidebar.share.button")}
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
                {t("sidebar.settings")}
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
                {viewedBy ? t("guest.backToAccount") : t("guest.leave")}
              </Item>
            </button>
          ) : (
            <NavLink
              to="/logout"
              onClick={onNavigate}
              className={itemClass(false)}
            >
              <Item active={false} icon={LogOut}>
                {t("sidebar.logout")}
              </Item>
            </NavLink>
          )}
        </div>
      </nav>

      <div className="text-muted-foreground flex items-center justify-between gap-2 px-3 text-xs">
        <span className="truncate">
          {user
            ? viewedBy
              ? t("sidebar.viewing", { name: user.username })
              : guest
                ? t("sidebar.guestAt", { name: user.username })
                : user.username
            : ""}
        </span>
        {version.data && (
          <button
            type="button"
            onClick={() => setNotesOpen(true)}
            className="hover:text-foreground flex shrink-0 items-center gap-1 rounded transition-colors"
            title={`${t("releaseNotes.open")} (${version.data.version})`}
            aria-haspopup="dialog"
          >
            {formatVersion(version.data.version)}
            {version.data.update && (
              <ArrowUpCircle
                className="text-signal size-4"
                aria-label={t("sidebar.updateAvailable")}
              />
            )}
          </button>
        )}
      </div>
      {version.data && (
        <ReleaseNotesDialog
          open={notesOpen}
          onOpenChange={setNotesOpen}
          version={version.data.version}
        />
      )}
    </div>
  );
}
