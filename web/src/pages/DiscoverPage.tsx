import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Sparkles } from "@gravity-ui/icons";
import { api, type MediaItem } from "@/api/client";
import { appStore } from "@/state/store";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { PosterCard } from "@/components/media/PosterCard";

export function DiscoverPage() {
  const navigate = useNavigate();
  const accent = useStore(appStore, (s) => s.accent);
  const { launchMedia } = usePlaybackLauncher();
  const [selectedGenre, setSelectedGenre] = useState<string>("All");
  const [sort, setSort] = useState<"rating" | "newest" | "year" | "title">(
    "rating",
  );

  const { data: genres = [] } = useQuery({
    queryKey: ["genres"],
    queryFn: async () => {
      const { data } = await api.GET("/genres");
      return data?.items ?? [];
    },
  });

  const { data: mediaData, isLoading } = useQuery({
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
      return data;
    },
  });

  const openMedia = (item: MediaItem) => {
    void navigate({
      to: item.kind === "series" ? "/series/$mediaId" : "/movie/$mediaId",
      params: { mediaId: item.id },
    });
  };

  const items = mediaData?.items ?? [];

  return (
    <div className="p-6 sm:p-10 space-y-8">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
            <Sparkles className="w-5 h-5" style={{ color: accent }} /> Discover
          </h1>
          <p className="text-xs text-white/45 mt-1">
            Explore genres, top-rated releases, and recently indexed titles
          </p>
        </div>
        <div className="flex items-center gap-1.5 p-1 rounded-full bg-[#09090B] border border-white/[0.08]">
          {(
            [
              { id: "rating", label: "Top Rated" },
              { id: "newest", label: "Recently Added" },
              { id: "year", label: "Release Year" },
              { id: "title", label: "A–Z" },
            ] as const
          ).map((s) => (
            <button
              key={s.id}
              type="button"
              onClick={() => setSort(s.id)}
              style={
                sort === s.id
                  ? { backgroundColor: accent, color: "#000000" }
                  : undefined
              }
              className={`px-3 py-1 rounded-full text-[11px] font-semibold transition-all cursor-pointer ${
                sort === s.id ? "" : "text-white/55 hover:text-white"
              }`}
            >
              {s.label}
            </button>
          ))}
        </div>
      </div>

      {/* Genre Pills */}
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          onClick={() => setSelectedGenre("All")}
          style={
            selectedGenre === "All"
              ? { backgroundColor: accent, color: "#000000" }
              : undefined
          }
          className={`px-3.5 py-1.5 rounded-full text-xs font-semibold border transition-all cursor-pointer ${
            selectedGenre === "All"
              ? "border-transparent"
              : "bg-[#09090B] border-white/[0.09] text-white/65 hover:text-white"
          }`}
        >
          All Genres
        </button>
        {genres.map((g) => (
          <button
            key={g.name}
            type="button"
            onClick={() => setSelectedGenre(g.name)}
            style={
              selectedGenre === g.name
                ? { backgroundColor: accent, color: "#000000" }
                : undefined
            }
            className={`px-3.5 py-1.5 rounded-full text-xs font-semibold border transition-all cursor-pointer ${
              selectedGenre === g.name
                ? "border-transparent"
                : "bg-[#09090B] border-white/[0.09] text-white/65 hover:text-white"
            }`}
          >
            {g.name}{" "}
            <span className="font-mono text-[10px] opacity-60 ml-1">
              {g.itemCount}
            </span>
          </button>
        ))}
      </div>

      {/* Grid */}
      {isLoading ? (
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 animate-pulse">
          {Array.from({ length: 12 }).map((_, i) => (
            <div key={i} className="aspect-[2/3] rounded-2xl bg-[#09090B]" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <div className="p-12 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center text-xs text-white/45">
          No indexed titles match this genre yet.
        </div>
      ) : (
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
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
