import {
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
} from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { api } from "@/api/client";
import { appStore, clearSession, setUser } from "@/state/store";
import { useAetherSSE } from "@/hooks/useSSE";
import { SilkyRailShell } from "@/components/shell/SilkyRailShell";
import { CommandPalette } from "@/components/shell/CommandPalette";
import { AetherPlayerOverlay } from "@/components/player/AetherPlayerOverlay";
import { AuthPage } from "@/pages/AuthPage";
import { HomePage } from "@/pages/HomePage";
import { DiscoverPage } from "@/pages/DiscoverPage";
import { CalendarPage } from "@/pages/CalendarPage";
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

  useAetherSSE();

  useQuery({
    queryKey: ["auth", "me", accessToken],
    queryFn: async () => {
      const { data, response } = await api.GET("/auth/me");
      if (response.status === 401) {
        clearSession();
        return null;
      }
      if (data) {
        setUser(data);
      }
      return data ?? null;
    },
    enabled: !!accessToken,
    staleTime: 60_000,
    retry: false,
  });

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

function MoviesRoutePage() {
  return <BrowsePage kind="movie" />;
}

function TvRoutePage() {
  return <BrowsePage kind="series" />;
}

function MovieDetailRoutePage() {
  const { mediaId } = movieDetailRoute.useParams();
  return <MovieDetailPage mediaId={mediaId} />;
}

function SeriesDetailRoutePage() {
  const { mediaId } = seriesDetailRoute.useParams();
  return <SeriesDetailPage mediaId={mediaId} />;
}

function SearchRoutePage() {
  const { q, mode } = searchRoute.useSearch();
  return (
    <SearchPage
      key={`${mode ?? "keyword"}:${q ?? ""}`}
      initialQuery={q}
      initialMode={mode}
    />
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

const calendarRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/calendar",
  component: CalendarPage,
});

const moviesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/movies",
  component: MoviesRoutePage,
});

const tvRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/tv",
  component: TvRoutePage,
});

const libraryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/library",
  component: LibraryPage,
});

const movieDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/movie/$mediaId",
  component: MovieDetailRoutePage,
});

const seriesDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/series/$mediaId",
  component: SeriesDetailRoutePage,
});

const searchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/search",
  validateSearch: (
    search: Record<string, unknown>,
  ): { q?: string; mode?: "keyword" | "vibe" } => ({
    q: typeof search.q === "string" ? search.q : undefined,
    mode:
      search.mode === "vibe"
        ? "vibe"
        : search.mode === "keyword"
          ? "keyword"
          : undefined,
  }),
  component: SearchRoutePage,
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
  calendarRoute,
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
