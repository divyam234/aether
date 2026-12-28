import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { LayoutCellsLarge, ListUl, PlayFill } from "@gravity-ui/icons";
import { api, type MediaItem } from "@/api/client";
import { appStore } from "@/state/store";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { MediaArt } from "@/components/media/MediaArt";
import { PosterCard } from "@/components/media/PosterCard";
import { Select } from "@/components/ui/primitives";

export function LibraryPage() {
  const navigate = useNavigate();
  const accent = useStore(appStore, (s) => s.accent);
  const { launchMedia } = usePlaybackLauncher();

  const [libraryId, setLibraryId] = useState<string>("");
  const [kind, setKind] = useState<"" | "movie" | "series">("");
  const [sort, setSort] = useState<"title" | "newest" | "rating" | "year">(
    "title",
  );
  const [viewMode, setViewMode] = useState<"grid" | "list">("grid");

  const { data: libraries = [] } = useQuery({
    queryKey: ["libraries"],
    queryFn: async () => {
      const { data } = await api.GET("/libraries");
      return data?.items ?? [];
    },
  });

  const { data: mediaData, isLoading } = useQuery({
    queryKey: ["media", { libraryId, kind, sort }],
    queryFn: async () => {
      const { data } = await api.GET("/media", {
        params: {
          query: {
            libraryId: libraryId || undefined,
            kind: kind || undefined,
            sort,
            limit: 100,
          },
        },
      });
      return data;
    },
  });

  const items = mediaData?.items ?? [];
  const total = mediaData?.total ?? 0;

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
          <h1 className="text-2xl font-bold tracking-tight">Library</h1>
          <p className="font-mono text-[11px] text-white/45 mt-1">
            {total} indexed titles
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2.5">
          <Select
            aria-label="Filter by library"
            value={libraryId}
            onChange={(e) => setLibraryId(e.target.value)}
          >
            <option value="">All Libraries</option>
            {libraries.map((lib) => (
              <option key={lib.id} value={lib.id}>
                {lib.name} ({lib.kind})
              </option>
            ))}
          </Select>

          <Select
            aria-label="Filter by media type"
            value={kind}
            onChange={(e) => setKind(e.target.value as "" | "movie" | "series")}
          >
            <option value="">Movies &amp; Series</option>
            <option value="movie">Movies Only</option>
            <option value="series">Series Only</option>
          </Select>

          <Select
            aria-label="Sort library"
            value={sort}
            onChange={(e) =>
              setSort(e.target.value as "title" | "newest" | "rating" | "year")
            }
          >
            <option value="title">Sort: Title A–Z</option>
            <option value="newest">Sort: Recently Added</option>
            <option value="rating">Sort: Highest Rated</option>
            <option value="year">Sort: Release Year</option>
          </Select>

          <div className="flex items-center p-1 rounded-xl bg-[#09090B] border border-white/[0.08]">
            <button
              type="button"
              aria-label="Grid view"
              onClick={() => setViewMode("grid")}
              style={
                viewMode === "grid"
                  ? { backgroundColor: accent, color: "#000" }
                  : undefined
              }
              className="p-1.5 rounded-lg text-white/55 hover:text-white cursor-pointer"
            >
              <LayoutCellsLarge className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              aria-label="List view"
              onClick={() => setViewMode("list")}
              style={
                viewMode === "list"
                  ? { backgroundColor: accent, color: "#000" }
                  : undefined
              }
              className="p-1.5 rounded-lg text-white/55 hover:text-white cursor-pointer"
            >
              <ListUl className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>
      </div>

      {isLoading ? (
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 animate-pulse">
          {Array.from({ length: 12 }).map((_, i) => (
            <div key={i} className="aspect-[2/3] rounded-2xl bg-[#09090B]" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <div className="p-12 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center text-xs text-white/45">
          No media found for the selected filters.
        </div>
      ) : viewMode === "grid" ? (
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
      ) : (
        <div className="space-y-2">
          {items.map((item) => (
            <div
              key={item.id}
              onClick={() => openMedia(item)}
              className="p-3 rounded-2xl bg-[#09090B] border border-white/[0.08] hover:border-white/[0.2] flex items-center gap-4 cursor-pointer transition-colors"
            >
              <div className="w-11 h-16 rounded-lg overflow-hidden shrink-0">
                <MediaArt
                  src={item.posterUrl}
                  alt={item.title}
                  accentColor={item.accentColor}
                  aspect="poster"
                  className="w-full h-full"
                />
              </div>
              <div className="flex-1 min-w-0">
                <div className="text-sm font-semibold truncate">
                  {item.title}
                </div>
                <div className="font-mono text-[11px] text-white/45 truncate">
                  {item.releaseYear ?? "—"} · {item.kind} ·{" "}
                  {item.genres.slice(0, 3).join(", ")}
                </div>
              </div>
              {typeof item.rating === "number" && item.rating > 0 && (
                <span className="font-mono text-xs text-white/75">
                  ★ {item.rating.toFixed(1)}
                </span>
              )}
              <button
                type="button"
                aria-label={`Play ${item.title}`}
                onClick={(e) => {
                  e.stopPropagation();
                  void launchMedia(item);
                }}
                className="p-2.5 rounded-full bg-white/10 hover:bg-white hover:text-black transition-colors cursor-pointer"
              >
                <PlayFill className="w-3.5 h-3.5" />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
