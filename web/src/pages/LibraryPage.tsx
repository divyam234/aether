import { useMemo, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { LayoutCellsLarge, ListUl, PlayFill } from "@gravity-ui/icons";
import { api } from "@/api/client";
import { cn } from "@/lib/cn";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { MediaArt } from "@/components/media/MediaArt";
import { PosterCard } from "@/components/media/PosterCard";
import { WatchlistPage } from "@/pages/WatchlistPage";
import { ContinuePage } from "@/pages/ContinuePage";
import {
  BaseButton,
  EmptyState,
  PageHeader,
  PosterGridSkeleton,
  SegmentedTabs,
  Select,
  Surface,
} from "@/components/ui/primitives";

type LibraryTab = "watchlist" | "continue" | "local";
type KindFilter = "" | "movie" | "series";
type LibrarySort = "title" | "newest" | "rating" | "year";

const LIBRARY_TABS = [
  { value: "watchlist", label: "Watchlist" },
  { value: "continue", label: "Continue Watching" },
  { value: "local", label: "Local Files" },
] as const;

const KIND_OPTIONS = [
  { value: "", label: "Movies & Series" },
  { value: "movie", label: "Movies Only" },
  { value: "series", label: "Series Only" },
] as const;

const SORT_OPTIONS = [
  { value: "title", label: "Sort: Title A–Z" },
  { value: "newest", label: "Sort: Recently Added" },
  { value: "rating", label: "Sort: Highest Rated" },
  { value: "year", label: "Sort: Release Year" },
] as const;

const VIEW_MODES = [
  {
    value: "grid",
    label: <LayoutCellsLarge className="w-3.5 h-3.5" />,
    ariaLabel: "Grid view",
  },
  {
    value: "list",
    label: <ListUl className="w-3.5 h-3.5" />,
    ariaLabel: "List view",
  },
] as const;

export function LibraryPage() {
  const openMedia = useOpenMedia();
  const { launchMedia } = usePlaybackLauncher();

  const [tab, setTab] = useState<LibraryTab>("watchlist");
  const [libraryId, setLibraryId] = useState("");
  const [kind, setKind] = useState<KindFilter>("");
  const [sort, setSort] = useState<LibrarySort>("title");
  const [viewMode, setViewMode] = useState<"grid" | "list">("grid");

  const { data: libraries = [] } = useQuery({
    queryKey: ["libraries"],
    queryFn: async () => {
      const { data } = await api.GET("/libraries");
      return data?.items ?? [];
    },
  });

  const libraryOptions = useMemo(
    () => [
      { value: "", label: "All Libraries" },
      ...libraries.map((lib) => ({
        value: lib.id,
        label: `${lib.name} (${lib.kind})`,
      })),
    ],
    [libraries],
  );

  const {
    data: mediaData,
    isLoading,
    isPlaceholderData,
  } = useQuery({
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
      return {
        items: data?.items ?? [],
        total: data?.total ?? 0,
        resultKey: `${libraryId}:${kind}:${sort}`,
      };
    },
    placeholderData: keepPreviousData,
  });

  const items = mediaData?.items ?? [];
  const total = mediaData?.total ?? 0;

  return (
    <div className="space-y-2">
      <div className="px-6 sm:px-10 pt-6 sm:pt-10">
        <SegmentedTabs
          items={LIBRARY_TABS}
          value={tab}
          onChange={setTab}
          size="md"
        />
      </div>

      {tab === "watchlist" ? (
        <WatchlistPage />
      ) : tab === "continue" ? (
        <ContinuePage />
      ) : (
        <div className="p-6 sm:p-10 pt-4 space-y-6">
          <PageHeader
            title="Local Files"
            subtitle={`${total} local titles`}
            subtitleMono
            actions={
              <div className="flex flex-wrap items-center gap-2.5">
                <Select
                  ariaLabel="Filter by library"
                  value={libraryId}
                  onValueChange={setLibraryId}
                  options={libraryOptions}
                  className="w-[172px]"
                />

                <Select
                  ariaLabel="Filter by media type"
                  value={kind}
                  onValueChange={setKind}
                  options={KIND_OPTIONS}
                  className="w-[152px]"
                />

                <Select
                  ariaLabel="Sort library"
                  value={sort}
                  onValueChange={setSort}
                  options={SORT_OPTIONS}
                  className="w-[184px]"
                />

                <SegmentedTabs
                  items={VIEW_MODES}
                  value={viewMode}
                  onChange={setViewMode}
                  size="sm"
                />
              </div>
            }
          />

          {isLoading ? (
            <PosterGridSkeleton count={12} />
          ) : items.length === 0 ? (
            <EmptyState message="No media found for the selected filters." />
          ) : viewMode === "grid" ? (
            <div
              key={`grid:${mediaData?.resultKey}`}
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
          ) : (
            <div
              key={`list:${mediaData?.resultKey}`}
              className={cn(
                "space-y-2 transition-opacity duration-150 ease-[var(--ease-silky)]",
                isPlaceholderData ? "opacity-60" : "opacity-100",
              )}
            >
              {items.map((item) => (
                <Surface
                  key={item.id}
                  variant="card"
                  radius="2xl"
                  padding="none"
                  interactive
                  className="relative p-3 flex items-center gap-4"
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
                    <div className="font-mono tabular-nums text-[11px] text-ink-subtle truncate">
                      {item.releaseYear ?? "—"} · {item.kind} ·{" "}
                      {item.genres.slice(0, 3).join(", ")}
                    </div>
                  </div>
                  {typeof item.rating === "number" && item.rating > 0 && (
                    <span className="font-mono tabular-nums text-xs text-ink-secondary">
                      ★ {item.rating.toFixed(1)}
                    </span>
                  )}
                  <BaseButton
                    type="button"
                    aria-label={item.title}
                    onClick={() => openMedia(item)}
                    className="absolute inset-0 z-10 rounded-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-focus cursor-pointer"
                  />
                  <BaseButton
                    type="button"
                    aria-label={`Play ${item.title}`}
                    onClick={() => void launchMedia(item)}
                    className="relative z-20 p-2.5 rounded-full bg-surface-active hover:bg-ink hover:text-canvas transition-[background-color,color,transform] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer"
                  >
                    <PlayFill className="w-3.5 h-3.5" />
                  </BaseButton>
                </Surface>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
