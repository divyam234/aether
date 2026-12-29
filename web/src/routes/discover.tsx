import { createFileRoute } from "@tanstack/react-router";
import { $api } from "@/api/client";
import { appStore } from "@/state/store";
import { DiscoverPage } from "@/pages/DiscoverPage";

export const Route = createFileRoute("/discover")({
  loader: async ({ context: { queryClient } }) => {
    if (!appStore.state.accessToken) return;
    await Promise.all([
      queryClient.ensureQueryData($api.queryOptions("get", "/genres")),
      queryClient.ensureQueryData(
        $api.queryOptions("get", "/discover/explore", {
          params: { query: {} },
        }),
      ),
    ]);
  },
  component: DiscoverPage,
});
