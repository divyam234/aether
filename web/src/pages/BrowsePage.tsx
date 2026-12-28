import { useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Filmstrip, Tv } from "@gravity-ui/icons";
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
  Select,
} from "@/components/ui/primitives";

type BrowseSort = "newest" | "rating" | "title" | "year";

const SORT_OPTIONS = [
  { value: "newest", label: "Recently Added" },
  { value: "rating", label: "Highest Rated" },
  { value: "year", label: "Release Year" },
  { value: "title", label: "Title A–Z" },
] as const;

export function BrowsePage({ kind }: { kind: "movie" | "series" }) {
  const openMedia = useOpenMedia();
  const { launchMedia } = usePlaybackLauncher();
  const [genre, setGenre] = useState("");
  const [sort, setSort] = useState<BrowseSort>("newest");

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
    queryKey: ["browse", kind, genre, sort],
    queryFn: async () => {
      const { data } = await api.GET("/media", {
        params: {
          query: {
            kind,
            genre: genre || undefined,
            sort,
            limit: 100,
          },
        },
      });
      return {
        items: data?.items ?? [],
        total: data?.total ?? 0,
        resultKey: `${kind}:${genre}:${sort}`,
      };
    },
    placeholderData: keepPreviousData,
  });

  const items = mediaData?.items ?? [];
  const Icon = kind === "movie" ? Filmstrip : Tv;

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        icon={Icon}
        title={kind === "movie" ? "Movies" : "TV & Anime"}
        subtitle={`${mediaData?.total ?? 0} ${kind === "movie" ? "movies" : "series"} indexed`}
        subtitleMono
        actions={
          <Select
            ariaLabel="Sort titles"
            value={sort}
            onValueChange={setSort}
            options={SORT_OPTIONS}
            className="w-[164px]"
          />
        }
      />

      <div className="flex items-center gap-2 overflow-x-auto no-scrollbar h-9">
        <FilterPill size="sm" active={!genre} onClick={() => setGenre("")}>
          All
        </FilterPill>
        {genresLoading
          ? (["bg-1", "bg-2", "bg-3", "bg-4", "bg-5"] as const).map((key) => (
              <div
                key={key}
                className="h-7 w-20 rounded-full shrink-0 aether-skeleton"
              />
            ))
          : genres.slice(0, 14).map((g) => (
              <FilterPill
                key={g.name}
                size="sm"
                active={genre === g.name}
                onClick={() => setGenre(g.name)}
              >
                {g.name}
              </FilterPill>
            ))}
      </div>

      {isLoading ? (
        <PosterGridSkeleton count={12} />
      ) : items.length === 0 ? (
        <EmptyState
          message={`No ${kind === "movie" ? "movies" : "series"} indexed yet.`}
        />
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
