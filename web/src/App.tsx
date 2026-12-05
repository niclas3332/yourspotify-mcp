import { lazy, Suspense, type ReactNode } from "react";
import { Navigate, Route, Routes } from "react-router";
import { AppProvider } from "@/context/app-context";
import { PlaylistProvider } from "@/context/playlist-context";
import {
  AppShell,
  RequireOwner,
  RequireUser,
} from "@/components/layout/AppShell";
import { Spinner } from "@/components/States";
import Login from "@/pages/Login";
import Logout from "@/pages/Logout";
import RegistrationsDisabled from "@/pages/RegistrationsDisabled";
import NotFound from "@/pages/NotFound";

// Pages are split per route; charts (Recharts) load only where used.
const Home = lazy(() => import("@/pages/Home"));
const AllStats = lazy(() => import("@/pages/AllStats"));
const TopSongs = lazy(() => import("@/pages/TopSongs"));
const TopArtists = lazy(() => import("@/pages/TopArtists"));
const TopAlbums = lazy(() => import("@/pages/TopAlbums"));
const Sessions = lazy(() => import("@/pages/Sessions"));
const Affinity = lazy(() => import("@/pages/Affinity"));
const AffinityResult = lazy(() => import("@/pages/AffinityResult"));
const ArtistPage = lazy(() => import("@/pages/ArtistPage"));
const AlbumPage = lazy(() => import("@/pages/AlbumPage"));
const SongPage = lazy(() => import("@/pages/SongPage"));
const Skips = lazy(() => import("@/pages/Skips"));
const Superlikes = lazy(() => import("@/pages/Superlikes"));
const Settings = lazy(() => import("@/pages/settings/Settings"));
const Cleanup = lazy(() => import("@/pages/Cleanup"));
const Backups = lazy(() => import("@/pages/Backups"));
const BackupPlaylist = lazy(() => import("@/pages/BackupPlaylist"));
const Rediscover = lazy(() => import("@/pages/Rediscover"));
const Calendar = lazy(() => import("@/pages/Calendar"));
const Sources = lazy(() => import("@/pages/Sources"));
const SourceDetail = lazy(() => import("@/pages/SourceDetail"));
const SpotifyTop = lazy(() => import("@/pages/SpotifyTop"));
const Wrapped = lazy(() => import("@/pages/Wrapped"));
const WrappedView = lazy(() => import("@/pages/WrappedView"));

function Private({
  children,
  owner,
}: {
  children: ReactNode;
  owner?: boolean;
}) {
  return (
    <RequireUser>
      <AppShell>
        <Suspense fallback={<Spinner className="py-10" />}>
          {owner ? <RequireOwner>{children}</RequireOwner> : children}
        </Suspense>
      </AppShell>
    </RequireUser>
  );
}

export default function App() {
  return (
    <AppProvider>
      <PlaylistProvider>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route path="/logout" element={<Logout />} />
          <Route
            path="/registrations-disabled"
            element={<RegistrationsDisabled />}
          />
          <Route
            path="/"
            element={
              <Private>
                <Home />
              </Private>
            }
          />
          <Route
            path="/all"
            element={
              <Private>
                <AllStats />
              </Private>
            }
          />
          <Route
            path="/sessions"
            element={
              <Private>
                <Sessions />
              </Private>
            }
          />
          <Route
            path="/skips"
            element={
              <Private>
                <Skips />
              </Private>
            }
          />
          <Route
            path="/superlikes"
            element={
              <Private>
                <Superlikes />
              </Private>
            }
          />
          <Route
            path="/calendar"
            element={
              <Private>
                <Calendar />
              </Private>
            }
          />
          <Route
            path="/sources"
            element={
              <Private>
                <Sources />
              </Private>
            }
          />
          <Route
            path="/sources/detail"
            element={
              <Private>
                <SourceDetail />
              </Private>
            }
          />
          <Route
            path="/spotify-top"
            element={
              <Private>
                <SpotifyTop />
              </Private>
            }
          />
          <Route
            path="/wrapped"
            element={
              <Private owner>
                <Wrapped />
              </Private>
            }
          />
          <Route
            path="/wrapped/:id"
            element={
              <Private owner>
                <WrappedView />
              </Private>
            }
          />
          <Route
            path="/rediscover"
            element={
              <Private>
                <Rediscover />
              </Private>
            }
          />
          <Route
            path="/cleanup"
            element={
              <Private owner>
                <Cleanup />
              </Private>
            }
          />
          <Route
            path="/cleanup/:sourceId"
            element={
              <Private owner>
                <Cleanup />
              </Private>
            }
          />
          <Route
            path="/backups"
            element={
              <Private owner>
                <Backups />
              </Private>
            }
          />
          <Route
            path="/backups/:playlistId"
            element={
              <Private owner>
                <BackupPlaylist />
              </Private>
            }
          />
          <Route
            path="/backups/:playlistId/:versionId"
            element={
              <Private owner>
                <BackupPlaylist />
              </Private>
            }
          />
          <Route
            path="/top/songs"
            element={
              <Private>
                <TopSongs />
              </Private>
            }
          />
          <Route
            path="/top/artists"
            element={
              <Private>
                <TopArtists />
              </Private>
            }
          />
          <Route
            path="/top/albums"
            element={
              <Private>
                <TopAlbums />
              </Private>
            }
          />
          <Route
            path="/collaborative/affinity"
            element={
              <Private owner>
                <Affinity />
              </Private>
            }
          />
          <Route
            path="/collaborative/top/:type/:mode"
            element={
              <Private owner>
                <AffinityResult />
              </Private>
            }
          />
          <Route
            path="/artist/:id"
            element={
              <Private>
                <ArtistPage />
              </Private>
            }
          />
          <Route
            path="/album/:id"
            element={
              <Private>
                <AlbumPage />
              </Private>
            }
          />
          <Route
            path="/song/:id"
            element={
              <Private>
                <SongPage />
              </Private>
            }
          />
          <Route
            path="/settings"
            element={<Navigate to="/settings/account" replace />}
          />
          <Route
            path="/settings/:tab"
            element={
              <Private owner>
                <Settings />
              </Private>
            }
          />
          <Route
            path="*"
            element={
              <Private>
                <NotFound />
              </Private>
            }
          />
        </Routes>
      </PlaylistProvider>
    </AppProvider>
  );
}
