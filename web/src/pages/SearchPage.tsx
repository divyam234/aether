import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Magnifier } from "@gravity-ui/icons";
import { api } from "@/api/client";
import { cn } from "@/lib/cn";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { PosterCard } from "@/components/media/PosterCard";
import {
  EmptyState,
  Input,
  PageHeader,
  PosterGridSkeleton,
  Select,
} from "@/components/ui/primitives";

type KindFilter = "" | "movie" | "series";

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

export function SearchPage() {
  const openMedia = useOpenMedia();
  const { launchMedia } = usePlaybackLauncher();

  const [query, setQuery] = useState("");
  const debouncedQuery = useDebouncedValue(query.trim(), 180);
  const [kind, setKind] = useState<KindFilter>("");
  const [minRatingStr, setMinRatingStr] = useState("0");
  const minRating = Number(minRatingStr);

  const { data, isFetching, isLoading } = useQuery({
    queryKey: ["search", debouncedQuery, kind],
    queryFn: async () => {
      if (!debouncedQuery) {
        const { data: recent } = await api.GET("/media", {
          params: {
            query: { kind: kind || undefined, sort: "newest", limit: 24 },
          },
        });
        return { items: recent?.items ?? [], total: recent?.total ?? 0 };
      }
      const { data: res } = await api.GET("/search", {
        params: {
          query: { q: debouncedQuery, kind: kind || undefined, limit: 48 },
        },
      });
      return { items: res?.items ?? [], total: res?.total ?? 0 };
    },
    placeholderData: (prev) => prev,
  });

  const filtered = (data?.items ?? []).filter(
    (item) =>
      minRating === 0 ||
      (typeof item.rating === "number" && item.rating >= minRating),
  );

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        icon={Magnifier}
        title="Search"
        subtitle="Full-text search across movies, TV series, anime, genres, and metadata"
        actions={
          isFetching && !isLoading ? (
            <span className="font-mono text-[11px] text-ink-subtle">
              Updating…
            </span>
          ) : undefined
        }
      />

      <div className="flex flex-wrap items-center gap-3">
        <div className="flex-1 min-w-[220px]">
          <Input
            data-testid="search-page-input"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search titles, directors, genres..."
          />
        </div>
        <Select
          ariaLabel="Filter media type"
          value={kind}
          onValueChange={setKind}
          options={KIND_OPTIONS}
        />
        <Select
          ariaLabel="Minimum rating"
          value={minRatingStr}
          onValueChange={setMinRatingStr}
          options={RATING_OPTIONS}
        />
      </div>

      {isLoading ? (
        <PosterGridSkeleton count={12} />
      ) : filtered.length === 0 ? (
        <EmptyState message="No matching titles found." />
      ) : (
        <div
          className={cn(
            "grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 transition-opacity duration-150 ease-[var(--ease-silky)]",
            isFetching ? "opacity-60" : "opacity-100",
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
      )}
    </div>
  );
}
