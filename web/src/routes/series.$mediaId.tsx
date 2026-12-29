import { createFileRoute } from "@tanstack/react-router";
import { $api } from "@/api/client";
import { appStore } from "@/state/store";
import { SeriesDetailPage } from "@/pages/SeriesDetailPage";

function SeriesDetailRoutePage() {
  const { mediaId } = Route.useParams();
  return <SeriesDetailPage mediaId={mediaId} />;
}

export const Route = createFileRoute("/series/$mediaId")({
  loader: async ({ context: { queryClient }, params: { mediaId } }) => {
    if (!appStore.state.accessToken) return;
    await Promise.all([
      queryClient.ensureQueryData(
        $api.queryOptions("get", "/media/{mediaId}", {
          params: { path: { mediaId } },
        }),
      ),
      queryClient.ensureQueryData(
        $api.queryOptions("get", "/media/{mediaId}/similar", {
          params: { path: { mediaId }, query: { limit: 12 } },
        }),
      ),
    ]);
  },
  component: SeriesDetailRoutePage,
});
