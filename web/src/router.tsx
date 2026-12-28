import { useEffect } from "react";
import {
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
} from "@tanstack/react-router";
import { useStore } from "@tanstack/react-store";
import { api } from "@/api/client";
import { appStore, clearSession } from "@/state/store";
import { useAetherSSE } from "@/hooks/useSSE";
import { SilkyRailShell } from "@/components/shell/SilkyRailShell";
import { CommandPalette } from "@/components/shell/CommandPalette";
import { AetherPlayerOverlay } from "@/components/player/AetherPlayerOverlay";
import { AuthPage } from "@/pages/AuthPage";
import { HomePage } from "@/pages/HomePage";
import { DiscoverPage } from "@/pages/DiscoverPage";
import { LibraryPage } from "@/pages/LibraryPage";
import { BrowsePage } from "@/pages/BrowsePage";
import { MovieDetailPage } from "@/pages/MovieDetailPage";
import { SeriesDetailPage } from "@/pages/SeriesDetailPage";
import { SearchPage } from "@/pages/SearchPage";
import { ContinuePage } from "@/pages/ContinuePage";
import { WatchlistPage } from "@/pages/WatchlistPage";
import { SourcesPage } from "@/pages/SourcesPage";
import { ProfilesPage } from "@/pages/ProfilesPage";
import { ServerDashboardPage } from "@/pages/ServerDashboardPage";
import { LibraryMgmtPage } from "@/pages/LibraryMgmtPage";
import { SettingsPage } from "@/pages/SettingsPage";

function RootLayout() {
  const accessToken = useStore(appStore, (s) => s.accessToken);
  const accent = useStore(appStore, (s) => s.accent);
  const glowIntensity = useStore(appStore, (s) => s.glowIntensity);
  const tvMode = useStore(appStore, (s) => s.tvMode);

  useAetherSSE();

  useEffect(() => {
    document.documentElement.style.setProperty("--aether-accent", accent);
    document.documentElement.style.setProperty(
      "--aether-glow-intensity",
      String(glowIntensity),
    );
    document.documentElement.dataset.tvMode = tvMode ? "true" : "false";
  }, [accent, glowIntensity, tvMode]);

  useEffect(() => {
    if (!accessToken) return;
    let cancelled = false;
    void api.GET("/auth/me").then(({ data, response }) => {
      if (cancelled) return;
      if (response.status === 401) {
        clearSession();
        return;
      }
      if (data) {
        appStore.setState((prev) => ({ ...prev, user: data }));
      }
    });
    return () => {
      cancelled = true;
    };
  }, [accessToken]);

  if (!accessToken) {
    return <AuthPage />;
  }

  return (
    <>
      <SilkyRailShell>
        <Outlet />
      </SilkyRailShell>
      <CommandPalette />
      <AetherPlayerOverlay />
    </>
  );
}

const rootRoute = createRootRoute({
  component: RootLayout,
});

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: HomePage,
});

const discoverRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/discover",
  component: DiscoverPage,
});

const moviesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/movies",
  component: () => <BrowsePage kind="movie" />,
});

const tvRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/tv",
  component: () => <BrowsePage kind="series" />,
});

const libraryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/library",
  component: LibraryPage,
});

const movieDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/movie/$mediaId",
  component: function MovieDetailWrapper() {
    const { mediaId } = movieDetailRoute.useParams();
    return <MovieDetailPage mediaId={mediaId} />;
  },
});

const seriesDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/series/$mediaId",
  component: function SeriesDetailWrapper() {
    const { mediaId } = seriesDetailRoute.useParams();
    return <SeriesDetailPage mediaId={mediaId} />;
  },
});

const searchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/search",
  component: SearchPage,
});

const continueRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/continue",
  component: ContinuePage,
});

const watchlistRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/watchlist",
  component: WatchlistPage,
});

const sourcesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/sources",
  component: SourcesPage,
});

const profilesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/profiles",
  component: ProfilesPage,
});

const serverRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/server",
  component: ServerDashboardPage,
});

const libraryMgmtRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/library-mgmt",
  component: LibraryMgmtPage,
});

const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings",
  component: SettingsPage,
});

const routeTree = rootRoute.addChildren([
  indexRoute,
  discoverRoute,
  moviesRoute,
  tvRoute,
  libraryRoute,
  movieDetailRoute,
  seriesDetailRoute,
  searchRoute,
  continueRoute,
  watchlistRoute,
  sourcesRoute,
  profilesRoute,
  serverRoute,
  libraryMgmtRoute,
  settingsRoute,
]);

export const router = createRouter({
  routeTree,
  defaultPreload: "intent",
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
