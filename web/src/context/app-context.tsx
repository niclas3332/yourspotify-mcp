// Global app state: logged-in user (or guest), global preferences, accounts,
// the global interval and the theme. Replaces your_spotify's redux user/
// settings/admin modules and the Wrapper component.
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { useLocation, useNavigate } from "react-router";
import {
  getPublicToken,
  getViewAs,
  setPublicToken,
  setUnauthorizedHandler,
  setViewAs,
} from "@/api/client";
import { api } from "@/api/endpoints";
import type { Account, DarkMode, GlobalPreferences, User } from "@/api/types";
import { setDateLocale } from "@/lib/date";
import {
  DEFAULT_DETAIL,
  queryToDetail,
  resolveInterval,
  stripIntervalParams,
  type Interval,
  type IntervalDetail,
} from "@/lib/intervals";

import { GLOBAL_PREFIX } from "@/lib/share";
export { GLOBAL_PREFIX };
const DARK_MODE_KEY = "ys-dark-mode";

interface AppState {
  /** /api/me answered (user may still be null). */
  loaded: boolean;
  user: User | null;
  /** Read-only view: someone's stats with a public token, or an admin viewing another account. */
  guest: boolean;
  /** Set when an admin views another account (user = viewed account). */
  viewedBy: { id: string; username: string } | null;
  prefs: GlobalPreferences | null;
  accounts: Account[];
  intervalDetail: IntervalDetail;
  interval: Interval;
  setIntervalDetail: (detail: IntervalDetail) => void;
  darkMode: DarkMode;
  setDarkMode: (mode: DarkMode) => void;
  refreshUser: () => Promise<void>;
  leaveGuestView: () => void;
  /** Admin only: view another account read-only. */
  startViewAs: (userId: string) => void;
}

const AppContext = createContext<AppState | null>(null);

/** Reads ?token= and the global interval params once, before the first request. */
function readInitialUrl(): { detail: IntervalDetail | null } {
  const params = new URLSearchParams(window.location.search);
  const token = params.get("token");
  if (token) setPublicToken(token);
  return { detail: queryToDetail(params, GLOBAL_PREFIX) };
}

export function AppProvider({ children }: { children: ReactNode }) {
  const navigate = useNavigate();
  const location = useLocation();
  const queryClient = useQueryClient();

  const [initial] = useState(readInitialUrl);
  const [selection, setSelection] = useState<{
    detail: IntervalDetail;
    now: Date;
  }>(() => ({
    detail: initial.detail ?? DEFAULT_DETAIL,
    now: new Date(),
  }));
  const [guestDarkMode, setGuestDarkMode] = useState<DarkMode | null>(null);

  // Remove token and interval params from the address bar (once, like the original Wrapper).
  useEffect(() => {
    const params = new URLSearchParams(location.search);
    if (
      !params.has("token") &&
      !params.has(`${GLOBAL_PREFIX}name`) &&
      !params.has(`${GLOBAL_PREFIX}type`)
    )
      return;
    const cleaned = stripIntervalParams(params, GLOBAL_PREFIX);
    cleaned.delete("token");
    const search = cleaned.toString();
    navigate(
      { pathname: location.pathname, search: search ? `?${search}` : "" },
      { replace: true },
    );
    // only on first render
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 401 → /login with client-side navigation.
  useEffect(() => {
    setUnauthorizedHandler(() => {
      if (window.location.pathname !== "/login") {
        queryClient.setQueryData(["me"], { status: false });
        navigate("/login");
      }
    });
  }, [navigate, queryClient]);

  const meQuery = useQuery({
    queryKey: ["me"],
    queryFn: api.me,
    staleTime: 60_000,
  });
  const prefsQuery = useQuery({
    queryKey: ["global-preferences"],
    queryFn: api.globalPreferences,
    staleTime: 60_000,
  });

  const me = meQuery.data;
  const user = me?.status ? me.user : null;
  const guest = Boolean(
    user && (me?.status ? (me.guest ?? Boolean(getPublicToken())) : false),
  );
  const viewedBy = me?.status ? (me.viewedBy ?? null) : null;

  // A stored admin view the server did not accept (no admin anymore, account deleted): drop it.
  useEffect(() => {
    if (me?.status && !me.viewedBy && getViewAs()) {
      setViewAs(null);
      void queryClient.invalidateQueries();
    }
  }, [me, queryClient]);

  const accountsQuery = useQuery({
    queryKey: ["accounts"],
    queryFn: api.accounts,
    enabled: Boolean(user),
    staleTime: 60_000,
  });

  // Dates: guests use the browser locale (as in your_spotify), owners their setting.
  const dateFormat = guest
    ? "default"
    : (user?.settings.dateFormat ?? "default");
  // Module-level locale, set before the children render (idempotent).
  setDateLocale(dateFormat);

  const darkMode: DarkMode =
    guestDarkMode ?? user?.settings.darkMode ?? readStoredDarkMode();
  useApplyDarkMode(darkMode);

  const interval = useMemo(
    () =>
      resolveInterval(selection.detail, user?.firstListenedAt, selection.now),
    [selection, user?.firstListenedAt],
  );

  const setIntervalDetail = useCallback((detail: IntervalDetail) => {
    setSelection({ detail, now: new Date() });
  }, []);

  const refreshUser = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: ["me"] });
  }, [queryClient]);

  const setDarkMode = useCallback(
    (mode: DarkMode) => {
      if (guest || !user) {
        setGuestDarkMode(mode);
        return;
      }
      queryClient.setQueryData(["me"], (old: typeof me) =>
        old && old.status
          ? {
              ...old,
              user: {
                ...old.user,
                settings: { ...old.user.settings, darkMode: mode },
              },
            }
          : old,
      );
      void api.setSetting("darkMode", mode).catch(() => {
        void refreshUser();
      });
    },
    [guest, user, queryClient, refreshUser],
  );

  const leaveGuestView = useCallback(() => {
    const wasViewing = Boolean(getViewAs());
    setPublicToken(null);
    setViewAs(null);
    window.location.assign(wasViewing ? "/settings/admin" : "/");
  }, []);

  // Full reload, so no cached data of the own account is shown in the view.
  const startViewAs = useCallback((userId: string) => {
    setPublicToken(null);
    setViewAs(userId);
    window.location.assign("/");
  }, []);

  const value: AppState = {
    loaded: meQuery.isFetched || meQuery.isError,
    user,
    guest,
    viewedBy,
    prefs: prefsQuery.data ?? null,
    accounts: accountsQuery.data ?? [],
    intervalDetail: selection.detail,
    interval,
    setIntervalDetail,
    darkMode,
    setDarkMode,
    refreshUser,
    leaveGuestView,
    startViewAs,
  };

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>;
}

export function useApp(): AppState {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error("useApp outside AppProvider");
  return ctx;
}

/** The logged-in user; only call below <RequireUser>. */
export function useUser(): User {
  const { user } = useApp();
  if (!user) throw new Error("useUser without user");
  return user;
}

function readStoredDarkMode(): DarkMode {
  try {
    const v = localStorage.getItem(DARK_MODE_KEY);
    if (v === "dark" || v === "light" || v === "follow") return v;
  } catch {
    // ignore
  }
  return "follow";
}

function useApplyDarkMode(mode: DarkMode) {
  useEffect(() => {
    try {
      localStorage.setItem(DARK_MODE_KEY, mode);
    } catch {
      // ignore
    }
    const mql = window.matchMedia("(prefers-color-scheme: dark)");
    const apply = () => {
      const dark = mode === "dark" || (mode === "follow" && mql.matches);
      document.documentElement.classList.toggle("dark", dark);
    };
    apply();
    mql.addEventListener("change", apply);
    return () => mql.removeEventListener("change", apply);
  }, [mode]);
}
