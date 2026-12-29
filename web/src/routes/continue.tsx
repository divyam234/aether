import { createFileRoute } from "@tanstack/react-router";
import { ContinuePage } from "@/pages/ContinuePage";

export const Route = createFileRoute("/continue")({
  component: ContinuePage,
});
