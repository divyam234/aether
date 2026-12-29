import { createFileRoute } from "@tanstack/react-router";
import { $api } from "@/api/client";
import { appStore } from "@/state/store";
import { HomePage } from "@/pages/HomePage";

export const Route = createFileRoute("/")({
  loader: async ({ context: { queryClient } }) => {
    if (!appStore.state.accessToken) return;
    await Promise.all([
      queryClient.ensureQueryData($api.queryOptions("get", "/home")),
      queryClient.ensureQueryData(
        $api.queryOptions("get", "/discover/explore"),
      ),
    ]);
  },
  component: HomePage,
});
