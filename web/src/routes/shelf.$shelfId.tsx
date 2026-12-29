import { createFileRoute } from "@tanstack/react-router";
import { $api } from "@/api/client";
import { appStore } from "@/state/store";
import { ShelfPage } from "@/pages/ShelfPage";

function ShelfRoutePage() {
  const { shelfId } = Route.useParams();
  return <ShelfPage key={shelfId} shelfId={shelfId} />;
}

export const Route = createFileRoute("/shelf/$shelfId")({
  loader: async ({ context: { queryClient } }) => {
    if (!appStore.state.accessToken) return;
    await queryClient.ensureQueryData(
      $api.queryOptions("get", "/discover/explore"),
    );
  },
  component: ShelfRoutePage,
});
