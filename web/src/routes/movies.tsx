import { createFileRoute } from "@tanstack/react-router";
import { BrowsePage } from "@/pages/BrowsePage";

function MoviesRoutePage() {
  return <BrowsePage kind="movie" />;
}

export const Route = createFileRoute("/movies")({
  component: MoviesRoutePage,
});
