import { createFileRoute } from "@tanstack/react-router";
import { LibraryMgmtPage } from "@/pages/LibraryMgmtPage";

export const Route = createFileRoute("/library-mgmt")({
  component: LibraryMgmtPage,
});
