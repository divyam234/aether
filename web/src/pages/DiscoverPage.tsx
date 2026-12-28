import { useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Calendar, Sparkles } from "@gravity-ui/icons";
import {
  api,
  type CatalogSourceSummary,
  type DiscoveryShelf,
} from "@/api/client";
import { cn } from "@/lib/cn";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { CatalogPosterCard } from "@/components/media/CatalogPosterCard";
import { DiscoveryPosterCard } from "@/components/media/DiscoveryPosterCard";
import { PosterCard } from "@/components/media/PosterCard";
import {
  Badge,
  Button,
  EmptyState,
  FilterPill,
  PageHeader,
  PosterGridSkeleton,
  SegmentedTabs,
  Select,
} from "@/components/ui/primitives";

type DiscoverSort = "rating" | "newest" | "year" | "title";
type MediaKindFilter = "" | "movie" | "series";
type AnimeSeason = "WINTER" | "SPRING" | "SUMMER" | "FALL";

const SORT_ITEMS = [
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

const ANIME_GENRES = [
  "Action",
  "Adventure",
  "Fantasy",
  "Sci-Fi",
  "Drama",
  "Comedy",
  "Romance",
] as const;

const ANIME_SEASONS: readonly { value: AnimeSeason; label: string }[] = [
  { value: "WINTER", label: "Winter" },
  { value: "SPRING", label: "Spring" },
  { value: "SUMMER", label: "Summer" },
  { value: "FALL", label: "Fall" },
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
  const navigate = useNavigate();
  const openMedia = useOpenMedia();
  const { launchMedia } = usePlaybackLauncher();
  const { openCatalogItem, materializingId } = useMaterializeCatalog();

  const [mode, setMode] = useState<string>("explore");
  const [selectedGenre, setSelectedGenre] = useState("All");
  const [kindFilter, setKindFilter] = useState<MediaKindFilter>("");
  const [minRatingStr, setMinRatingStr] = useState("0");
  const [animeSeason, setAnimeSeason] =
    useState<AnimeSeason>(currentAnimeSeason());
  const [sort, setSort] = useState<DiscoverSort>("rating");
  const [knownCatalogs, setKnownCatalogs] = useState<CatalogSourceSummary[]>(
    [],
  );

  const selectedCatalog = useMemo(
    () => knownCatalogs.find((c) => catalogSourceKey(c) === mode) ?? null,
    [knownCatalogs, mode],
  );

  const isExploreMode =
    mode === "explore" ||
    mode === "tmdb" ||
    mode === "anilist" ||
    mode === "curated";

  const { data: genres = [], isLoading: genresLoading } = useQuery({
    queryKey: ["genres"],
    queryFn: async () => {
      const { data } = await api.GET("/genres");
      return data?.items ?? [];
    },
  });

  const {
    data: exploreData,
    isLoading: exploreLoading,
    isPlaceholderData: explorePlaceholder,
  } = useQuery({
    queryKey: [
      "discover-explore",
      mode,
      kindFilter,
      selectedGenre,
      minRatingStr,
      animeSeason,
      sort,
    ],
    queryFn: async () => {
      const provider = mode === "tmdb" || mode === "anilist" ? mode : undefined;
      const minRating = Number(minRatingStr);
      const { data } = await api.GET("/discover/explore", {
        params: {
          query: {
            provider,
            kind: kindFilter || undefined,
            genre: selectedGenre === "All" ? undefined : selectedGenre,
            minRating: minRating > 0 ? minRating : undefined,
            season: mode === "anilist" ? animeSeason : undefined,
            sort,
          },
        },
      });
      return {
        shelves: data?.shelves ?? [],
        providers: data?.providers ?? [],
        curatedLists: data?.curatedLists ?? [],
        resultKey: `${mode}:${kindFilter}:${selectedGenre}:${minRatingStr}:${animeSeason}:${sort}`,
      };
    },
    enabled: isExploreMode,
    placeholderData: keepPreviousData,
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

  const visibleShelves = useMemo<DiscoveryShelf[]>(() => {
    const all = exploreData?.shelves ?? [];
    if (mode === "curated") {
      return all.filter(
        (sh) => sh.provider === "mdblist" || sh.provider === "trakt",
      );
    }
    return all;
  }, [exploreData?.shelves, mode]);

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
  };

  const tmdbConfig = exploreData?.providers.find((p) => p.provider === "tmdb");
  const aniConfig = exploreData?.providers.find(
    (p) => p.provider === "anilist",
  );
  const hasEnabledCuratedList = (exploreData?.curatedLists ?? []).some(
    (l) => l.enabled,
  );

  const renderShelf = (shelf: DiscoveryShelf) => (
    <section key={shelf.id} className="space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <div className="flex items-center gap-2 min-w-0">
          <h2 className="text-sm font-semibold truncate">{shelf.title}</h2>
          <Badge tone="neutral" shape="tag" mono className="uppercase">
            {shelf.provider}
          </Badge>
        </div>
        {shelf.subtitle && (
          <span className="text-[11px] text-ink-subtle truncate">
            {shelf.subtitle}
          </span>
        )}
      </div>
      <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
        {shelf.items.map((item) => (
          <DiscoveryPosterCard
            key={item.id}
            item={item}
            busy={materializingId === item.id}
            onOpen={(di) => void openCatalogItem(di)}
          />
        ))}
      </div>
    </section>
  );

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        icon={Sparkles}
        title="Discover"
        subtitle="Explore TMDB, AniList, curated lists, add-on catalogs, and your local library"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="surface"
              size="sm"
              onClick={() => void navigate({ to: "/calendar" })}
            >
              <Calendar className="w-4 h-4" /> Calendar
            </Button>
            {(mode === "explore" || mode === "local" || mode === "tmdb") && (
              <SegmentedTabs
                items={SORT_ITEMS}
                value={sort}
                onChange={setSort}
                pill
                size="sm"
              />
            )}
          </div>
        }
      />

      {/* Primary Source Filter Strip (always fixed h-9 for 0.0000 CLS) */}
      <div className="flex items-center gap-2 overflow-x-auto no-scrollbar h-9">
        <FilterPill
          active={mode === "explore"}
          onClick={() => handleSelectMode("explore")}
        >
          All / Explore
        </FilterPill>
        <FilterPill
          active={mode === "local"}
          onClick={() => handleSelectMode("local")}
        >
          On My Server
        </FilterPill>
        <FilterPill
          active={mode === "tmdb"}
          onClick={() => handleSelectMode("tmdb")}
        >
          TMDB
        </FilterPill>
        <FilterPill
          active={mode === "anilist"}
          onClick={() => handleSelectMode("anilist")}
        >
          AniList
        </FilterPill>
        <FilterPill
          active={mode === "curated"}
          onClick={() => handleSelectMode("curated")}
        >
          Curated Lists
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

      {/* Secondary Filter Strip (always fixed h-9 for 0.0000 CLS) */}
      <div className="flex items-center gap-2 overflow-x-auto no-scrollbar h-9">
        {mode === "tmdb" ? (
          <>
            <FilterPill
              active={kindFilter === ""}
              onClick={() => setKindFilter("")}
            >
              All
            </FilterPill>
            <FilterPill
              active={kindFilter === "movie"}
              onClick={() => setKindFilter("movie")}
            >
              Movies
            </FilterPill>
            <FilterPill
              active={kindFilter === "series"}
              onClick={() => setKindFilter("series")}
            >
              Series
            </FilterPill>
            <FilterPill
              active={selectedGenre === "All"}
              onClick={() => setSelectedGenre("All")}
            >
              All Genres
            </FilterPill>
            {FALLBACK_GENRES.map((g) => (
              <FilterPill
                key={g}
                active={selectedGenre === g}
                onClick={() => setSelectedGenre(g)}
              >
                {g}
              </FilterPill>
            ))}
            <Select
              ariaLabel="Minimum rating"
              value={minRatingStr}
              onValueChange={setMinRatingStr}
              options={MIN_RATING_OPTIONS}
              className="w-[122px] h-7 py-0 px-2.5 text-[11px] shrink-0"
            />
          </>
        ) : mode === "anilist" ? (
          <>
            {ANIME_SEASONS.map((s) => (
              <FilterPill
                key={s.value}
                active={animeSeason === s.value}
                onClick={() => setAnimeSeason(s.value)}
              >
                {s.label}
              </FilterPill>
            ))}
            <FilterPill
              active={selectedGenre === "All"}
              onClick={() => setSelectedGenre("All")}
            >
              All Genres
            </FilterPill>
            {ANIME_GENRES.map((g) => (
              <FilterPill
                key={g}
                active={selectedGenre === g}
                onClick={() => setSelectedGenre(g)}
              >
                {g}
              </FilterPill>
            ))}
          </>
        ) : mode === "curated" ? (
          <>
            <FilterPill
              active={kindFilter === ""}
              onClick={() => setKindFilter("")}
            >
              All
            </FilterPill>
            <FilterPill
              active={kindFilter === "movie"}
              onClick={() => setKindFilter("movie")}
            >
              Movies
            </FilterPill>
            <FilterPill
              active={kindFilter === "series"}
              onClick={() => setKindFilter("series")}
            >
              Series
            </FilterPill>
          </>
        ) : (
          <>
            <FilterPill
              active={selectedGenre === "All"}
              onClick={() => setSelectedGenre("All")}
            >
              All Genres
            </FilterPill>
            {selectedCatalog !== null && selectedCatalog.genres.length > 0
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
                : genres.length > 0
                  ? genres.map((g) => (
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
                    ))
                  : FALLBACK_GENRES.map((g) => (
                      <FilterPill
                        key={g}
                        active={selectedGenre === g}
                        onClick={() => setSelectedGenre(g)}
                      >
                        {g}
                      </FilterPill>
                    ))}
          </>
        )}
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
      ) : mode === "tmdb" ? (
        exploreLoading ? (
          <PosterGridSkeleton count={12} />
        ) : !tmdbConfig?.configured || !tmdbConfig.enabled ? (
          <EmptyState
            icon={Sparkles}
            message="TMDB is not configured or is currently disabled."
            action={
              <Button
                variant="accent"
                size="sm"
                onClick={() => void navigate({ to: "/sources" })}
              >
                Configure in Sources &amp; Add-ons
              </Button>
            }
          />
        ) : visibleShelves.length === 0 ? (
          <EmptyState message="No TMDB titles matched these filters." />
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
              <Button
                variant="accent"
                size="sm"
                onClick={() => void navigate({ to: "/sources" })}
              >
                Configure in Sources &amp; Add-ons
              </Button>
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
      ) : mode === "curated" ? (
        exploreLoading ? (
          <PosterGridSkeleton count={12} />
        ) : !hasEnabledCuratedList ? (
          <EmptyState
            icon={Sparkles}
            message="No MDBList or Trakt curated shelves are enabled yet."
            action={
              <Button
                variant="accent"
                size="sm"
                onClick={() => void navigate({ to: "/sources" })}
              >
                Configure in Sources &amp; Add-ons
              </Button>
            }
          />
        ) : visibleShelves.length === 0 ? (
          <EmptyState message="No items returned from your curated shelves yet." />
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
          message="Connect discovery providers, curated lists, or add a local media library to populate Discover."
          action={
            <div className="flex flex-wrap items-center justify-center gap-2">
              <Button
                variant="accent"
                size="sm"
                onClick={() => void navigate({ to: "/sources" })}
              >
                Configure Sources
              </Button>
              <Button
                variant="surface"
                size="sm"
                onClick={() => void navigate({ to: "/library-mgmt" })}
              >
                Add Media Library
              </Button>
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
