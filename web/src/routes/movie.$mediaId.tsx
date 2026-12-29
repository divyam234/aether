import { createFileRoute } from "@tanstack/react-router";
import { $api } from "@/api/client";
import { appStore } from "@/state/store";
import { MovieDetailPage } from "@/pages/MovieDetailPage";

function MovieDetailRoutePage() {
  const { mediaId } = Route.useParams();
  return <MovieDetailPage mediaId={mediaId} />;
}

export const Route = createFileRoute("/movie/$mediaId")({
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
  component: MovieDetailRoutePage,
});
