import { useMemo, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Sparkles } from "@gravity-ui/icons";
import { api, type CatalogSourceSummary } from "@/api/client";
import { cn } from "@/lib/cn";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { CatalogPosterCard } from "@/components/media/CatalogPosterCard";
import { PosterCard } from "@/components/media/PosterCard";
import {
  EmptyState,
  FilterPill,
  PageHeader,
  PosterGridSkeleton,
  SegmentedTabs,
} from "@/components/ui/primitives";

type DiscoverSort = "rating" | "newest" | "year" | "title";

const SORT_ITEMS = [
  { value: "rating", label: "Top Rated" },
  { value: "newest", label: "Recently Added" },
  { value: "year", label: "Release Year" },
  { value: "title", label: "A–Z" },
] as const;

function catalogSourceKey(c: CatalogSourceSummary): string {
  return `cat:${c.addonId}:${c.type}:${c.catalogId}`;
}

export function DiscoverPage() {
  const openMedia = useOpenMedia();
  const { launchMedia } = usePlaybackLauncher();
  const { openCatalogItem, materializingId } = useMaterializeCatalog();
  const [selectedSource, setSelectedSource] = useState<string>("all");
  const [selectedGenre, setSelectedGenre] = useState("All");
  const [sort, setSort] = useState<DiscoverSort>("rating");
  const [knownCatalogs, setKnownCatalogs] = useState<CatalogSourceSummary[]>(
    [],
  );

  const selectedCatalog = useMemo(
    () =>
      knownCatalogs.find((c) => catalogSourceKey(c) === selectedSource) ?? null,
    [knownCatalogs, selectedSource],
  );

  const { data: genres = [], isLoading: genresLoading } = useQuery({
    queryKey: ["genres"],
    queryFn: async () => {
      const { data } = await api.GET("/genres");
      return data?.items ?? [];
    },
  });

  const {
    data: mediaData,
    isLoading: localLoading,
    isPlaceholderData: localPlaceholder,
  } = useQuery({
    queryKey: ["discover", selectedGenre, sort],
    queryFn: async () => {
      const { data } = await api.GET("/media", {
        params: {
          query: {
            genre: selectedGenre === "All" ? undefined : selectedGenre,
            sort,
            limit: 48,
          },
        },
      });
      return {
        items: data?.items ?? [],
        total: data?.total ?? 0,
        resultKey: `${selectedGenre}:${sort}`,
      };
    },
    enabled: selectedSource === "all" || selectedSource === "local",
    placeholderData: keepPreviousData,
  });

  const {
    data: catalogData,
    isLoading: catalogLoading,
    isPlaceholderData: catalogPlaceholder,
  } = useQuery({
    queryKey: ["catalog-browse", selectedSource, selectedGenre],
    queryFn: async () => {
      const { data } = await api.GET("/catalog/browse", {
        params: {
          query: selectedCatalog
            ? {
                addonId: selectedCatalog.addonId,
                catalogId: selectedCatalog.catalogId,
                kind: selectedCatalog.type === "series" ? "series" : "movie",
                genre: selectedGenre === "All" ? undefined : selectedGenre,
              }
            : {
                genre: selectedGenre === "All" ? undefined : selectedGenre,
              },
        },
      });
      const catalogs = data?.catalogs ?? [];
      if (catalogs.length > 0 && !selectedCatalog) {
        setKnownCatalogs(catalogs);
      }
      return {
        items: data?.items ?? [],
        catalogs,
        resultKey: `${selectedSource}:${selectedGenre}`,
      };
    },
    enabled: selectedSource !== "local",
    placeholderData: keepPreviousData,
  });

  const catalogs =
    knownCatalogs.length > 0 ? knownCatalogs : (catalogData?.catalogs ?? []);
  const localItems = useMemo(() => mediaData?.items ?? [], [mediaData?.items]);
  const rawCatalogItems = useMemo(
    () => catalogData?.items ?? [],
    [catalogData?.items],
  );

  const dedupedCatalogItems = useMemo(() => {
    if (selectedSource !== "all") return rawCatalogItems;
    const localIds = new Set(localItems.map((m) => m.id));
    return rawCatalogItems.filter(
      (ci) => !ci.localMediaId || !localIds.has(ci.localMediaId),
    );
  }, [rawCatalogItems, localItems, selectedSource]);

  const showRemoteGenres =
    selectedCatalog !== null && selectedCatalog.genres.length > 0;

  const handleSelectSource = (next: string) => {
    setSelectedSource(next);
    setSelectedGenre("All");
  };

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        icon={Sparkles}
        title="Discover"
        subtitle="Explore local libraries and add-on catalogs in one unified feed"
        actions={
          selectedSource === "all" || selectedSource === "local" ? (
            <SegmentedTabs
              items={SORT_ITEMS}
              value={sort}
              onChange={setSort}
              pill
              size="sm"
            />
          ) : undefined
        }
      />

      {/* Source Filter Strip (always fixed h-9 for 0.0000 CLS) */}
      <div className="flex items-center gap-2 overflow-x-auto no-scrollbar h-9">
        <FilterPill
          active={selectedSource === "all"}
          onClick={() => handleSelectSource("all")}
        >
          All Sources
        </FilterPill>
        <FilterPill
          active={selectedSource === "local"}
          onClick={() => handleSelectSource("local")}
        >
          On My Server
        </FilterPill>
        {catalogs.map((cat) => {
          const key = catalogSourceKey(cat);
          return (
            <FilterPill
              key={key}
              active={selectedSource === key}
              onClick={() => handleSelectSource(key)}
            >
              {cat.name}
            </FilterPill>
          );
        })}
      </div>

      {/* Genre Pills (always fixed h-9 for 0.0000 CLS) */}
      <div className="flex items-center gap-2 overflow-x-auto no-scrollbar h-9">
        <FilterPill
          active={selectedGenre === "All"}
          onClick={() => setSelectedGenre("All")}
        >
          All Genres
        </FilterPill>
        {showRemoteGenres
          ? selectedCatalog.genres.map((g) => (
              <FilterPill
                key={g}
                active={selectedGenre === g}
                onClick={() => setSelectedGenre(g)}
              >
                {g}
              </FilterPill>
            ))
          : genresLoading
            ? (["g-1", "g-2", "g-3", "g-4", "g-5"] as const).map((key) => (
                <div
                  key={key}
                  className="h-7 w-20 rounded-full shrink-0 aether-skeleton"
                />
              ))
            : genres.map((g) => (
                <FilterPill
                  key={g.name}
                  active={selectedGenre === g.name}
                  onClick={() => setSelectedGenre(g.name)}
                >
                  {g.name}
                  <span className="font-mono tabular-nums text-[10px] opacity-60 ml-1">
                    {g.itemCount}
                  </span>
                </FilterPill>
              ))}
      </div>

      {/* Results */}
      {selectedSource === "local" ? (
        localLoading ? (
          <PosterGridSkeleton count={12} />
        ) : localItems.length === 0 ? (
          <EmptyState message="No indexed titles match this genre yet." />
        ) : (
          <div
            key={mediaData?.resultKey}
            className={cn(
              "grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 transition-opacity duration-150 ease-[var(--ease-silky)]",
              localPlaceholder ? "opacity-60" : "opacity-100",
            )}
          >
            {localItems.map((item) => (
              <PosterCard
                key={item.id}
                item={item}
                onOpen={openMedia}
                onPlay={(m) => void launchMedia(m)}
              />
            ))}
          </div>
        )
      ) : selectedCatalog !== null ? (
        catalogLoading ? (
          <PosterGridSkeleton count={12} />
        ) : rawCatalogItems.length === 0 ? (
          <EmptyState message="No titles returned by this catalog add-on." />
        ) : (
          <div
            key={catalogData?.resultKey}
            className={cn(
              "grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 transition-opacity duration-150 ease-[var(--ease-silky)]",
              catalogPlaceholder ? "opacity-60" : "opacity-100",
            )}
          >
            {rawCatalogItems.map((item) => (
              <CatalogPosterCard
                key={item.id}
                item={item}
                busy={materializingId === item.id}
                onOpen={(ci) => void openCatalogItem(ci)}
              />
            ))}
          </div>
        )
      ) : localLoading && catalogLoading ? (
        <PosterGridSkeleton count={12} />
      ) : localItems.length === 0 && dedupedCatalogItems.length === 0 ? (
        <EmptyState message="No indexed titles or catalog add-on items available yet." />
      ) : (
        <div className="space-y-8">
          {localItems.length > 0 && (
            <div
              key={mediaData?.resultKey}
              className={cn(
                "grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 transition-opacity duration-150 ease-[var(--ease-silky)]",
                localPlaceholder ? "opacity-60" : "opacity-100",
              )}
            >
              {localItems.map((item) => (
                <PosterCard
                  key={item.id}
                  item={item}
                  onOpen={openMedia}
                  onPlay={(m) => void launchMedia(m)}
                />
              ))}
            </div>
          )}

          {dedupedCatalogItems.length > 0 && (
            <section className="space-y-4">
              {localItems.length > 0 && (
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-semibold">
                    From Add-on Catalogs
                  </h2>
                  <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                    {dedupedCatalogItems.length} titles
                  </span>
                </div>
              )}
              <div
                key={catalogData?.resultKey}
                className={cn(
                  "grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 transition-opacity duration-150 ease-[var(--ease-silky)]",
                  catalogPlaceholder ? "opacity-60" : "opacity-100",
                )}
              >
                {dedupedCatalogItems.map((item) => (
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
        </div>
      )}
    </div>
  );
}
