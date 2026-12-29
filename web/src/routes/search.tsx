import { createFileRoute } from "@tanstack/react-router";
import { SearchPage } from "@/pages/SearchPage";

function SearchRoutePage() {
  const { q, mode } = Route.useSearch();
  return (
    <SearchPage
      key={`${mode ?? "keyword"}:${q ?? ""}`}
      initialQuery={q}
      initialMode={mode}
    />
  );
}

export const Route = createFileRoute("/search")({
  validateSearch: (
    search: Record<string, unknown>,
  ): { q?: string; mode?: "keyword" | "vibe" } => ({
    q: typeof search.q === "string" ? search.q : undefined,
    mode:
      search.mode === "vibe"
        ? "vibe"
        : search.mode === "keyword"
          ? "keyword"
          : undefined,
  }),
  component: SearchRoutePage,
});
