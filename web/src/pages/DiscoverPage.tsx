import { useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Sparkles } from "@gravity-ui/icons";
import { api } from "@/api/client";
import { cn } from "@/lib/cn";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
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

export function DiscoverPage() {
  const openMedia = useOpenMedia();
  const { launchMedia } = usePlaybackLauncher();
  const [selectedGenre, setSelectedGenre] = useState("All");
  const [sort, setSort] = useState<DiscoverSort>("rating");

  const { data: genres = [], isLoading: genresLoading } = useQuery({
    queryKey: ["genres"],
    queryFn: async () => {
      const { data } = await api.GET("/genres");
      return data?.items ?? [];
    },
  });

  const {
    data: mediaData,
    isLoading,
    isPlaceholderData,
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
    placeholderData: keepPreviousData,
  });

  const items = mediaData?.items ?? [];

  return (
    <div className="p-6 sm:p-10 space-y-8">
      <PageHeader
        icon={Sparkles}
        title="Discover"
        subtitle="Explore genres, top-rated releases, and recently indexed titles"
        actions={
          <SegmentedTabs
            items={SORT_ITEMS}
            value={sort}
            onChange={setSort}
            pill
            size="sm"
          />
        }
      />

      {/* Genre Pills */}
      <div className="flex items-center gap-2 overflow-x-auto no-scrollbar h-9">
        <FilterPill
          active={selectedGenre === "All"}
          onClick={() => setSelectedGenre("All")}
        >
          All Genres
        </FilterPill>
        {genresLoading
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

      {/* Grid */}
      {isLoading ? (
        <PosterGridSkeleton count={12} />
      ) : items.length === 0 ? (
        <EmptyState message="No indexed titles match this genre yet." />
      ) : (
        <div
          key={mediaData?.resultKey}
          className={cn(
            "grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 transition-opacity duration-150 ease-[var(--ease-silky)]",
            isPlaceholderData ? "opacity-60" : "opacity-100",
          )}
        >
          {items.map((item) => (
            <PosterCard
              key={item.id}
              item={item}
              onOpen={openMedia}
              onPlay={(m) => void launchMedia(m)}
            />
          ))}
        </div>
      )}
    </div>
  );
}
