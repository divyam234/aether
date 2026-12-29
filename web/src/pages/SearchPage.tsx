import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { MagicWand, Magnifier } from "@gravity-ui/icons";
import { api } from "@/api/client";
import { cn } from "@/lib/cn";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { CatalogPosterCard } from "@/components/media/CatalogPosterCard";
import { PosterCard } from "@/components/media/PosterCard";
import {
  Badge,
  ButtonLink,
  EmptyState,
  FilterPill,
  Input,
  PageHeader,
  PosterGridSkeleton,
  SegmentedTabs,
  Select,
} from "@/components/ui/primitives";

type KindFilter = "" | "movie" | "series";
type SearchMode = "keyword" | "vibe";

const SEARCH_MODE_ITEMS = [
  { value: "keyword", label: "Keyword", testId: "search-mode-keyword" },
  { value: "vibe", label: "Vibe AI", testId: "search-mode-vibe" },
] as const;

const VIBE_PROMPTS = [
  "Rainy cyberpunk detective noir",
  "Cozy Studio Ghibli comfort fantasy",
  "Mind-bending time loop sci-fi",
  "Slow-burn psychological mystery",
] as const;

const KIND_OPTIONS = [
  { value: "", label: "All Types" },
  { value: "movie", label: "Movies" },
  { value: "series", label: "Series" },
] as const;

const RATING_OPTIONS = [
  { value: "0", label: "Any Rating" },
  { value: "7", label: "★ 7.0+" },
  { value: "8", label: "★ 8.0+" },
  { value: "8.5", label: "★ 8.5+" },
] as const;

export function SearchPage({
  initialQuery = "",
  initialMode = "keyword",
}: {
  initialQuery?: string;
  initialMode?: SearchMode;
} = {}) {
  const openMedia = useOpenMedia();
  const { launchMedia } = usePlaybackLauncher();
  const { openCatalogItem, materializingId } = useMaterializeCatalog();

  const [mode, setMode] = useState<SearchMode>(initialMode);
  const [query, setQuery] = useState(initialQuery);
  const debouncedQuery = useDebouncedValue(query.trim(), 180);
  const [kind, setKind] = useState<KindFilter>("");
  const [minRatingStr, setMinRatingStr] = useState("0");
  const minRating = Number(minRatingStr);

  const { data, isFetching, isLoading, isPlaceholderData } = useQuery({
    queryKey: ["search", debouncedQuery, kind],
    queryFn: async () => {
      if (!debouncedQuery) {
        const { data: recent } = await api.GET("/media", {
          params: {
            query: { kind: kind || undefined, sort: "newest", limit: 24 },
          },
        });
        return {
          items: recent?.items ?? [],
          total: recent?.total ?? 0,
          resultKey: `:${kind}`,
        };
      }
      const { data: res } = await api.GET("/search", {
        params: {
          query: { q: debouncedQuery, kind: kind || undefined, limit: 48 },
        },
      });
      return {
        items: res?.items ?? [],
        total: res?.total ?? 0,
        resultKey: `${debouncedQuery}:${kind}`,
      };
    },
    enabled: false,
    placeholderData: (prev) => prev,
  });

  const { data: remoteData, isFetching: remoteFetching } = useQuery({
    queryKey: ["catalog-search", debouncedQuery, kind],
    queryFn: async () => {
      const { data: res } = await api.GET("/catalog/browse", {
        params: {
          query: {
            search: debouncedQuery,
            kind: kind || undefined,
          },
        },
      });
      return {
        items: res?.items ?? [],
        resultKey: `remote:${debouncedQuery}:${kind}`,
      };
    },
    enabled: mode === "keyword" && debouncedQuery.length >= 2,
    placeholderData: (prev) => prev,
  });

  const { data: embeddingStatus } = useQuery({
    queryKey: ["embedding-status"],
    queryFn: async () => {
      const { data: res } = await api.GET("/ai/embeddings/status");
      return res ?? null;
    },
    enabled: mode === "vibe",
  });

  const { data: vibeData, isFetching: vibeFetching } = useQuery({
    queryKey: ["vibe-search", debouncedQuery, kind],
    queryFn: async () => {
      const { data: res } = await api.GET("/search/vibe", {
        params: {
          query: {
            q: debouncedQuery,
            kind: kind || undefined,
            limit: 24,
          },
        },
      });
      return res ?? null;
    },
    enabled:
      mode === "vibe" &&
      debouncedQuery.length >= 2 &&
      !!embeddingStatus?.enabled &&
      (embeddingStatus?.indexedCount ?? 0) > 0,
  });

  const filtered = useMemo(
    () =>
      (data?.items ?? []).filter(
        (item) =>
          minRating === 0 ||
          (typeof item.rating === "number" && item.rating >= minRating),
      ),
    [data?.items, minRating],
  );

  const remoteFiltered = useMemo(() => {
    if (debouncedQuery.length < 2) return [];
    const localIds = new Set(filtered.map((item) => item.id));
    return (remoteData?.items ?? []).filter((ci) => {
      if (ci.localMediaId && localIds.has(ci.localMediaId)) return false;
      return (
        minRating === 0 ||
        (typeof ci.rating === "number" && ci.rating >= minRating)
      );
    });
  }, [debouncedQuery, filtered, remoteData?.items, minRating]);

  const vibeHits = useMemo(
    () =>
      (vibeData?.items ?? []).filter(
        (hit) =>
          minRating === 0 ||
          (typeof hit.item.rating === "number" && hit.item.rating >= minRating),
      ),
    [vibeData?.items, minRating],
  );

  const updating =
    mode === "keyword"
      ? (isFetching || remoteFetching) && !isLoading
      : vibeFetching && !!vibeData;

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        icon={mode === "vibe" ? MagicWand : Magnifier}
        title="Search"
        subtitle={
          mode === "vibe"
            ? "Natural-language semantic search powered by your local llama.cpp embeddings"
            : "Full-text search across local libraries and connected catalog add-ons"
        }
        actions={
          <SegmentedTabs
            items={SEARCH_MODE_ITEMS}
            value={mode}
            onChange={setMode}
            pill
            size="sm"
          />
        }
      />

      <div className="flex flex-wrap items-center gap-3">
        <div className="relative flex-1 min-w-[220px]">
          <Input
            data-testid="search-page-input"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={
              mode === "vibe"
                ? "Describe a mood, atmosphere, or plot — e.g. rainy cyberpunk detective noir..."
                : "Search titles, directors, genres..."
            }
            className="pr-20"
          />
          <span
            aria-live="polite"
            className={cn(
              "pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 font-mono text-[10px] text-ink-subtle transition-opacity duration-150 ease-[var(--ease-silky)]",
              updating ? "opacity-100" : "opacity-0",
            )}
          >
            Updating…
          </span>
        </div>
        <Select
          ariaLabel="Filter media type"
          value={kind}
          onValueChange={setKind}
          options={KIND_OPTIONS}
          className="w-[136px]"
        />
        <Select
          ariaLabel="Minimum rating"
          value={minRatingStr}
          onValueChange={setMinRatingStr}
          options={RATING_OPTIONS}
          className="w-[136px]"
        />
      </div>

      {mode === "vibe" && (
        <div className="flex items-center gap-2 overflow-x-auto no-scrollbar h-9">
          {VIBE_PROMPTS.map((prompt) => (
            <FilterPill
              key={prompt}
              active={query === prompt}
              onClick={() => setQuery(prompt)}
            >
              {prompt}
            </FilterPill>
          ))}
        </div>
      )}

      {mode === "vibe" ? (
        embeddingStatus && !embeddingStatus.enabled ? (
          <EmptyState
            icon={MagicWand}
            message="Local AI Vibe Search is disabled. Connect a llama.cpp or Ollama /v1/embeddings server in Sources & Add-ons."
            action={
              <ButtonLink variant="accent" size="sm" to="/sources">
                Configure Local AI
              </ButtonLink>
            }
          />
        ) : embeddingStatus && embeddingStatus.indexedCount === 0 ? (
          <EmptyState
            icon={MagicWand}
            message="Local AI is enabled, but no titles are embedded yet. Run Re-index in Sources & Add-ons."
            action={
              <ButtonLink variant="surface" size="sm" to="/sources">
                Open Sources &amp; Add-ons
              </ButtonLink>
            }
          />
        ) : debouncedQuery.length < 2 ? (
          <EmptyState
            icon={MagicWand}
            message="Describe a mood, theme, or pick a prompt above to search by semantic vibe."
          />
        ) : vibeFetching && !vibeData ? (
          <PosterGridSkeleton count={12} />
        ) : vibeHits.length === 0 ? (
          <EmptyState
            icon={MagicWand}
            message="No semantic matches found for this vibe."
          />
        ) : (
          <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
            {vibeHits.map((hit) => (
              <div key={hit.item.id} className="space-y-1.5">
                <PosterCard
                  item={hit.item}
                  onOpen={openMedia}
                  onPlay={(m) => void launchMedia(m)}
                />
                <div className="px-0.5">
                  <Badge tone="accent" shape="tag" mono>
                    {hit.matchPercent}% vibe
                  </Badge>
                </div>
              </div>
            ))}
          </div>
        )
      ) : debouncedQuery.length < 2 ? (
        <EmptyState message="Search 84,000+ movies & series by title, actor, director, studio, genre, year, or IMDb ID." />
      ) : remoteFetching && remoteFiltered.length === 0 ? (
        <PosterGridSkeleton count={12} />
      ) : filtered.length === 0 && remoteFiltered.length === 0 ? (
        <EmptyState message="No matching titles found." />
      ) : (
        <div className="space-y-8">
          {remoteFiltered.length > 0 && (
            <section className="space-y-4">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-semibold">Catalog Results</h2>
                <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                  {remoteFiltered.length} titles
                </span>
              </div>
              <div
                key={remoteData?.resultKey}
                className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4"
              >
                {remoteFiltered.map((item) => (
                  <CatalogPosterCard
                    key={item.id}
                    item={item}
                    busy={materializingId === item.id}
                    onOpen={(ci) => void openCatalogItem(ci)}
                  />
                ))}
              </div>
            </section>
          )}

          {filtered.length > 0 && (
            <section className="space-y-4">
              {remoteFiltered.length > 0 && (
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-semibold">In Your Library</h2>
                  <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                    {filtered.length} titles
                  </span>
                </div>
              )}
              <div
                key={data?.resultKey}
                className={cn(
                  "grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 transition-opacity duration-150 ease-[var(--ease-silky)]",
                  isPlaceholderData ? "opacity-60" : "opacity-100",
                )}
              >
                {filtered.map((item) => (
                  <PosterCard
                    key={item.id}
                    item={item}
                    onOpen={openMedia}
                    onPlay={(m) => void launchMedia(m)}
                  />
                ))}
              </div>
            </section>
          )}
        </div>
      )}
    </div>
  );
}
