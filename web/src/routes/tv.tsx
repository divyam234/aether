import { createFileRoute } from "@tanstack/react-router";
import { BrowsePage } from "@/pages/BrowsePage";

function TvRoutePage() {
  return <BrowsePage kind="series" />;
}

export const Route = createFileRoute("/tv")({
  component: TvRoutePage,
});
