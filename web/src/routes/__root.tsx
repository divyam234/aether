import { createRootRouteWithContext, Outlet } from "@tanstack/react-router";
import type { QueryClient } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { api } from "@/api/client";
import { appStore, clearSession, setUser } from "@/state/store";
import { useAetherSSE } from "@/hooks/useSSE";
import { SilkyRailShell } from "@/components/shell/SilkyRailShell";
import { CommandPalette } from "@/components/shell/CommandPalette";
import { AetherPlayerOverlay } from "@/components/player/AetherPlayerOverlay";
import { AuthPage } from "@/pages/AuthPage";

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

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()(
  {
    component: RootLayout,
  },
);
