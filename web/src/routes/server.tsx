import { createFileRoute } from "@tanstack/react-router";
import { ServerDashboardPage } from "@/pages/ServerDashboardPage";

export const Route = createFileRoute("/server")({
  component: ServerDashboardPage,
});
