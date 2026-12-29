import { useMemo, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Sparkles } from "@gravity-ui/icons";
import {
  $api,
  api,
  type CatalogSourceSummary,
  type DiscoveryShelf,
  type ExploreProviderFilter,
} from "@/api/client";
import { cn } from "@/lib/cn";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { CatalogPosterCard } from "@/components/media/CatalogPosterCard";
import { DiscoveryPosterCard } from "@/components/media/DiscoveryPosterCard";
import { HorizontalShelf } from "@/components/media/HorizontalShelf";
import { PosterCard } from "@/components/media/PosterCard";
import {
  ButtonLink,
  EmptyState,
  FilterPill,
  PageHeader,
  PosterGridSkeleton,
  Select,
} from "@/components/ui/primitives";

type DiscoverSort = "featured" | "rating" | "newest" | "year" | "title";
type MediaKindFilter = "" | "movie" | "series";
type AnimeSeason = "WINTER" | "SPRING" | "SUMMER" | "FALL";

const SORT_ITEMS = [
  { value: "featured", label: "Featured" },
  { value: "rating", label: "Top Rated" },
  { value: "newest", label: "Recently Added" },
  { value: "year", label: "Release Year" },
  { value: "title", label: "A–Z" },
] as const;

const FALLBACK_GENRES = [
  "Action",
  "Sci-Fi",
  "Drama",
  "Comedy",
  "Thriller",
  "Fantasy",
  "Animation",
] as const;

const MIN_RATING_OPTIONS = [
  { value: "0", label: "Any Rating" },
  { value: "7", label: "★ 7.0+" },
  { value: "8", label: "★ 8.0+" },
] as const;

function currentAnimeSeason(): AnimeSeason {
  const month = new Date().getUTCMonth() + 1;
  if (month <= 3) return "WINTER";
  if (month <= 6) return "SPRING";
  if (month <= 9) return "SUMMER";
  return "FALL";
}

function catalogSourceKey(c: CatalogSourceSummary): string {
  return `cat:${c.addonId}:${c.type}:${c.catalogId}`;
}

export function DiscoverPage() {
  const openMedia = useOpenMedia();
  const { launchMedia } = usePlaybackLauncher();
  const { openCatalogItem, materializingId } = useMaterializeCatalog();

  const [mode, setMode] = useState<string>("explore");
  const [selectedGenre, setSelectedGenre] = useState("All");
  const [kindFilter, setKindFilter] = useState<MediaKindFilter>("");
  const [minRatingStr, setMinRatingStr] = useState("0");
  const [animeSeason] = useState<AnimeSeason>(currentAnimeSeason());
  const [sort, setSort] = useState<DiscoverSort>("featured");
  const [knownCatalogs, setKnownCatalogs] = useState<CatalogSourceSummary[]>(
    [],
  );

  const selectedCatalog = useMemo(
    () => knownCatalogs.find((c) => catalogSourceKey(c) === mode) ?? null,
    [knownCatalogs, mode],
  );

  const isExploreMode =
    mode === "explore" || mode === "catalog" || mode === "anilist";

  $api.useSuspenseQuery("get", "/genres");

  const exploreQueryParams = useMemo(() => {
    const provider: ExploreProviderFilter | undefined =
      mode === "catalog"
        ? "catalog"
        : mode === "anilist"
          ? "anilist"
          : undefined;
    const minRating = Number(minRatingStr);
    const query: {
      provider?: ExploreProviderFilter;
      kind?: "movie" | "series";
      genre?: string;
      minRating?: number;
      season?: string;
      sort?: string;
    } = {};
    if (provider) query.provider = provider;
    if (kindFilter) query.kind = kindFilter;
    if (selectedGenre !== "All") query.genre = selectedGenre;
    if (minRating > 0) query.minRating = minRating;
    if (mode === "anilist") query.season = animeSeason;
    if (sort !== "featured") query.sort = sort;
    return query;
  }, [mode, kindFilter, selectedGenre, minRatingStr, animeSeason, sort]);

  const {
    data: exploreRaw,
    isLoading: exploreLoading,
    isPlaceholderData: explorePlaceholder,
  } = $api.useQuery(
    "get",
    "/discover/explore",
    {
      params: { query: exploreQueryParams },
    },
    {
      enabled: isExploreMode,
      placeholderData: keepPreviousData,
    },
  );

  const exploreData = useMemo(
    () => ({
      shelves: exploreRaw?.shelves ?? [],
      providers: exploreRaw?.providers ?? [],
      resultKey: `${mode}:${kindFilter}:${selectedGenre}:${minRatingStr}:${animeSeason}:${sort}`,
    }),
    [
      exploreRaw,
      mode,
      kindFilter,
      selectedGenre,
      minRatingStr,
      animeSeason,
      sort,
    ],
  );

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
            sort: sort === "featured" ? "rating" : sort,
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
    enabled: mode === "explore" || mode === "local",
    placeholderData: keepPreviousData,
  });

  const {
    data: catalogData,
    isLoading: catalogLoading,
    isPlaceholderData: catalogPlaceholder,
  } = useQuery({
    queryKey: ["catalog-browse", mode, selectedGenre],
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
        resultKey: `${mode}:${selectedGenre}`,
      };
    },
    enabled: mode === "explore" || selectedCatalog !== null,
    placeholderData: keepPreviousData,
  });

  const catalogs =
    knownCatalogs.length > 0 ? knownCatalogs : (catalogData?.catalogs ?? []);
  const localItems = useMemo(() => mediaData?.items ?? [], [mediaData?.items]);
  const rawCatalogItems = useMemo(
    () => catalogData?.items ?? [],
    [catalogData?.items],
  );

  const hasActiveFilter =
    kindFilter !== "" ||
    selectedGenre !== "All" ||
    Number(minRatingStr) > 0 ||
    sort !== "featured";

  const visibleShelves = useMemo<DiscoveryShelf[]>(() => {
    const all = exploreData?.shelves ?? [];
    if (mode === "catalog") {
      return all.filter((sh) => sh.provider === "catalog");
    }
    if (mode === "explore" && !hasActiveFilter) {
      const homeOnly = new Set([
        "for-you",
        "catalog-movies",
        "catalog-series",
      ]);
      return all.filter((sh) => !homeOnly.has(sh.id));
    }
    return all;
  }, [exploreData?.shelves, mode, hasActiveFilter]);

  const dedupedCatalogItems = useMemo(() => {
    if (mode !== "explore") return rawCatalogItems;
    const localIds = new Set(localItems.map((m) => m.id));
    return rawCatalogItems.filter(
      (ci) => !ci.localMediaId || !localIds.has(ci.localMediaId),
    );
  }, [rawCatalogItems, localItems, mode]);

  const handleSelectMode = (next: string) => {
    setMode(next);
    setSelectedGenre("All");
    setKindFilter("");
    setMinRatingStr("0");
  };

  const aniConfig = exploreData?.providers.find(
    (p) => p.provider === "anilist",
  );

  const renderShelf = (shelf: DiscoveryShelf) => (
    <HorizontalShelf
      key={shelf.id}
      title={shelf.title}
      subtitle={shelf.subtitle}
      shelfId={shelf.id}
    >
      {shelf.items.slice(0, 18).map((item) => (
        <div
          key={item.id}
          className="w-[148px] sm:w-[164px] md:w-[176px] shrink-0 snap-start"
        >
          <DiscoveryPosterCard
            item={item}
            busy={materializingId === item.id}
            onOpen={(di) => void openCatalogItem(di)}
          />
        </div>
      ))}
    </HorizontalShelf>
  );

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        title="Discover"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Select
              ariaLabel="Filter by media type"
              value={kindFilter}
              onValueChange={(v) => {
                setKindFilter(v);
                if (mode !== "explore" && mode !== "catalog") {
                  setMode("explore");
                }
              }}
              options={[
                { value: "" as const, label: "All Types" },
                { value: "movie" as const, label: "Movies" },
                { value: "series" as const, label: "Series" },
              ]}
              className="w-[122px]"
            />
            <Select
              ariaLabel="Sort titles"
              value={sort}
              onValueChange={setSort}
              options={SORT_ITEMS}
              className="w-[144px]"
            />
            <Select
              ariaLabel="Minimum rating"
              value={minRatingStr}
              onValueChange={setMinRatingStr}
              options={MIN_RATING_OPTIONS}
              className="w-[122px]"
            />
          </div>
        }
      />

      {/* Single slim Genre & Source Filter Rail */}
      <div className="flex items-center gap-1.5 overflow-x-auto no-scrollbar h-9">
        <FilterPill
          active={mode === "explore" && selectedGenre === "All"}
          onClick={() => {
            setMode("explore");
            setSelectedGenre("All");
          }}
        >
          All
        </FilterPill>
        {FALLBACK_GENRES.map((g) => (
          <FilterPill
            key={g}
            active={mode === "explore" && selectedGenre === g}
            onClick={() => {
              setMode("explore");
              setSelectedGenre(g);
            }}
          >
            {g}
          </FilterPill>
        ))}
        <FilterPill
          active={mode === "anilist"}
          onClick={() => handleSelectMode("anilist")}
        >
          Anime
        </FilterPill>
        {catalogs.map((cat) => {
          const key = catalogSourceKey(cat);
          return (
            <FilterPill
              key={key}
              active={mode === key}
              onClick={() => handleSelectMode(key)}
            >
              {cat.name}
            </FilterPill>
          );
        })}
      </div>

      {/* Results */}
      {mode === "local" ? (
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
      ) : mode === "catalog" ? (
        exploreLoading ? (
          <PosterGridSkeleton count={12} />
        ) : visibleShelves.length === 0 ? (
          <EmptyState message="No catalog titles matched these filters." />
        ) : (
          <div
            key={exploreData?.resultKey}
            className={cn(
              "space-y-10 transition-opacity duration-150 ease-[var(--ease-silky)]",
              explorePlaceholder ? "opacity-60" : "opacity-100",
            )}
          >
            {visibleShelves.map(renderShelf)}
          </div>
        )
      ) : mode === "anilist" ? (
        exploreLoading ? (
          <PosterGridSkeleton count={12} />
        ) : aniConfig && !aniConfig.enabled ? (
          <EmptyState
            icon={Sparkles}
            message="AniList discovery is currently disabled."
            action={
              <ButtonLink variant="accent" size="sm" to="/sources">
                Configure in Sources &amp; Add-ons
              </ButtonLink>
            }
          />
        ) : visibleShelves.length === 0 ? (
          <EmptyState message="No seasonal anime matched these filters right now." />
        ) : (
          <div
            key={exploreData?.resultKey}
            className={cn(
              "space-y-10 transition-opacity duration-150 ease-[var(--ease-silky)]",
              explorePlaceholder ? "opacity-60" : "opacity-100",
            )}
          >
            {visibleShelves.map(renderShelf)}
          </div>
        )
      ) : exploreLoading && localLoading && catalogLoading ? (
        <PosterGridSkeleton count={12} />
      ) : visibleShelves.length === 0 &&
        localItems.length === 0 &&
        dedupedCatalogItems.length === 0 ? (
        <EmptyState
          icon={Sparkles}
          message="Sync the local catalog, enable AniList, or add a local media library to populate Discover."
          action={
            <div className="flex flex-wrap items-center justify-center gap-2">
              <ButtonLink variant="accent" size="sm" to="/sources">
                Configure Sources
              </ButtonLink>
              <ButtonLink variant="surface" size="sm" to="/sources">
                Add Media Library
              </ButtonLink>
            </div>
          }
        />
      ) : (
        <div className="space-y-10">
          {visibleShelves.map(renderShelf)}

          {localItems.length > 0 && (
            <section className="space-y-4">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-semibold">On My Server</h2>
                <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                  {localItems.length} titles
                </span>
              </div>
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
            </section>
          )}

          {dedupedCatalogItems.length > 0 && (
            <section className="space-y-4">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-semibold">From Add-on Catalogs</h2>
                <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                  {dedupedCatalogItems.length} titles
                </span>
              </div>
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
