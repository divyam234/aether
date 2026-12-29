import { createFileRoute } from "@tanstack/react-router";
import { $api } from "@/api/client";
import { appStore } from "@/state/store";
import { CalendarPage } from "@/pages/CalendarPage";

export const Route = createFileRoute("/calendar")({
  loader: async ({ context: { queryClient } }) => {
    if (!appStore.state.accessToken) return;
    await queryClient.ensureQueryData(
      $api.queryOptions("get", "/discover/calendar"),
    );
  },
  component: CalendarPage,
});
