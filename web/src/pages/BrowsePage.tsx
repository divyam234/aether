import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Filmstrip, Tv } from "@gravity-ui/icons";
import { api, type MediaItem } from "@/api/client";
import { appStore } from "@/state/store";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { PosterCard } from "@/components/media/PosterCard";
import { Select } from "@/components/ui/primitives";

export function BrowsePage({ kind }: { kind: "movie" | "series" }) {
  const navigate = useNavigate();
  const accent = useStore(appStore, (s) => s.accent);
  const { launchMedia } = usePlaybackLauncher();
  const [genre, setGenre] = useState<string>("");
  const [sort, setSort] = useState<"newest" | "rating" | "title" | "year">(
    "newest",
  );

  const { data: genres = [] } = useQuery({
    queryKey: ["genres"],
    queryFn: async () => {
      const { data } = await api.GET("/genres");
      return data?.items ?? [];
    },
  });

  const { data: mediaData, isLoading } = useQuery({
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
      return data;
    },
  });

  const items = mediaData?.items ?? [];
  const Icon = kind === "movie" ? Filmstrip : Tv;

  const openMedia = (item: MediaItem) => {
    void navigate({
      to: item.kind === "series" ? "/series/$mediaId" : "/movie/$mediaId",
      params: { mediaId: item.id },
    });
  };

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
            <Icon className="w-5 h-5" style={{ color: accent }} />
            {kind === "movie" ? "Movies" : "TV & Anime"}
          </h1>
          <p className="font-mono text-[11px] text-white/45 mt-1">
            {mediaData?.total ?? 0} {kind === "movie" ? "movies" : "series"}{" "}
            indexed
          </p>
        </div>

        <Select
          aria-label="Sort titles"
          value={sort}
          onChange={(e) =>
            setSort(e.target.value as "newest" | "rating" | "title" | "year")
          }
        >
          <option value="newest">Recently Added</option>
          <option value="rating">Highest Rated</option>
          <option value="year">Release Year</option>
          <option value="title">Title A–Z</option>
        </Select>
      </div>

      {genres.length > 0 && (
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => setGenre("")}
            style={
              !genre ? { backgroundColor: accent, color: "#000" } : undefined
            }
            className={`px-3 py-1 rounded-full text-xs font-semibold border cursor-pointer ${
              !genre
                ? "border-transparent"
                : "bg-[#09090B] border-white/[0.09] text-white/60 hover:text-white"
            }`}
          >
            All
          </button>
          {genres.slice(0, 14).map((g) => (
            <button
              key={g.name}
              type="button"
              onClick={() => setGenre(g.name)}
              style={
                genre === g.name
                  ? { backgroundColor: accent, color: "#000" }
                  : undefined
              }
              className={`px-3 py-1 rounded-full text-xs font-semibold border cursor-pointer ${
                genre === g.name
                  ? "border-transparent"
                  : "bg-[#09090B] border-white/[0.09] text-white/60 hover:text-white"
              }`}
            >
              {g.name}
            </button>
          ))}
        </div>
      )}

      {isLoading ? (
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 animate-pulse">
          {Array.from({ length: 12 }).map((_, i) => (
            <div key={i} className="aspect-[2/3] rounded-2xl bg-[#09090B]" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <div className="p-12 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center text-xs text-white/45">
          No {kind === "movie" ? "movies" : "series"} indexed yet.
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
