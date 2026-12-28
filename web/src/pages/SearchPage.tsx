import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Magnifier } from "@gravity-ui/icons";
import { api, type MediaItem } from "@/api/client";
import { appStore } from "@/state/store";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { PosterCard } from "@/components/media/PosterCard";
import { Input, Select } from "@/components/ui/primitives";

export function SearchPage() {
  const navigate = useNavigate();
  const accent = useStore(appStore, (s) => s.accent);
  const { launchMedia } = usePlaybackLauncher();

  const [query, setQuery] = useState("");
  const [kind, setKind] = useState<"" | "movie" | "series">("");
  const [minRating, setMinRating] = useState<number>(0);

  const { data, isFetching } = useQuery({
    queryKey: ["search", query.trim(), kind],
    queryFn: async () => {
      if (!query.trim()) {
        const { data: recent } = await api.GET("/media", {
          params: {
            query: { kind: kind || undefined, sort: "newest", limit: 24 },
          },
        });
        return { items: recent?.items ?? [], total: recent?.total ?? 0 };
      }
      const { data: res } = await api.GET("/search", {
        params: {
          query: { q: query.trim(), kind: kind || undefined, limit: 48 },
        },
      });
      return { items: res?.items ?? [], total: res?.total ?? 0 };
    },
  });

  const filtered = (data?.items ?? []).filter(
    (item) =>
      minRating === 0 ||
      (typeof item.rating === "number" && item.rating >= minRating),
  );

  const openMedia = (item: MediaItem) => {
    void navigate({
      to: item.kind === "series" ? "/series/$mediaId" : "/movie/$mediaId",
      params: { mediaId: item.id },
    });
  };

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
          <Magnifier className="w-5 h-5" style={{ color: accent }} /> Search
        </h1>
        <p className="text-xs text-white/45 mt-1">
          Full-text search across movies, TV series, anime, genres, and metadata
        </p>
      </div>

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
          aria-label="Filter media type"
          value={kind}
          onChange={(e) => setKind(e.target.value as "" | "movie" | "series")}
        >
          <option value="">All Types</option>
          <option value="movie">Movies</option>
          <option value="series">Series</option>
        </Select>
        <Select
          aria-label="Minimum rating"
          value={String(minRating)}
          onChange={(e) => setMinRating(Number(e.target.value))}
        >
          <option value="0">Any Rating</option>
          <option value="7">★ 7.0+</option>
          <option value="8">★ 8.0+</option>
          <option value="8.5">★ 8.5+</option>
        </Select>
      </div>

      {isFetching ? (
        <div className="text-xs text-white/45 font-mono">Searching…</div>
      ) : filtered.length === 0 ? (
        <div className="p-12 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center text-xs text-white/45">
          No matching titles found.
        </div>
      ) : (
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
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
