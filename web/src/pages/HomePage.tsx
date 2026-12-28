import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import {
  Bookmark,
  BookmarkFill,
  ChevronRight,
  FolderPlus,
  PlayFill,
  Sparkles,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage, type MediaItem } from "@/api/client";
import { appStore } from "@/state/store";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { MediaArt } from "@/components/media/MediaArt";
import { PosterCard } from "@/components/media/PosterCard";
import { Button } from "@/components/ui/primitives";

export function HomePage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const accent = useStore(appStore, (s) => s.accent);
  const { launchMedia } = usePlaybackLauncher();

  const { data: home, isLoading } = useQuery({
    queryKey: ["home"],
    queryFn: async () => {
      const { data, error } = await api.GET("/home");
      if (error) throw error;
      return data;
    },
  });

  const { data: collectionsData } = useQuery({
    queryKey: ["collections"],
    queryFn: async () => {
      const { data } = await api.GET("/collections");
      return data?.items ?? [];
    },
  });

  const watchlistCol = collectionsData?.find((c) => c.kind === "watchlist");

  const { data: watchlistDetail } = useQuery({
    queryKey: ["collections", watchlistCol?.id],
    queryFn: async () => {
      if (!watchlistCol) return null;
      const { data } = await api.GET("/collections/{collectionId}", {
        params: { path: { collectionId: watchlistCol.id } },
      });
      return data ?? null;
    },
    enabled: !!watchlistCol?.id,
  });

  const watchlistIds = new Set((watchlistDetail?.items ?? []).map((i) => i.id));

  const toggleWatchlist = useMutation({
    mutationFn: async (item: MediaItem) => {
      let targetId = watchlistCol?.id;
      if (!targetId) {
        const created = await api.POST("/collections", {
          body: { name: "Watchlist", kind: "watchlist" },
        });
        if (created.error || !created.data) {
          throw new Error(
            extractErrorMessage(created.error, "Could not create Watchlist"),
          );
        }
        targetId = created.data.id;
      }
      if (watchlistIds.has(item.id)) {
        const { error } = await api.DELETE(
          "/collections/{collectionId}/items/{mediaItemId}",
          {
            params: { path: { collectionId: targetId, mediaItemId: item.id } },
          },
        );
        if (error) throw new Error(extractErrorMessage(error));
        return { added: false };
      }
      const { error } = await api.POST("/collections/{collectionId}/items", {
        body: { mediaItemId: item.id },
        params: { path: { collectionId: targetId } },
      });
      if (error) throw new Error(extractErrorMessage(error));
      return { added: true };
    },
    onSuccess: ({ added }) => {
      toast.success(added ? "Added to Watchlist" : "Removed from Watchlist");
      void queryClient.invalidateQueries({ queryKey: ["collections"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const openMedia = (item: MediaItem) => {
    if (item.kind === "series") {
      void navigate({ to: "/series/$mediaId", params: { mediaId: item.id } });
    } else {
      void navigate({ to: "/movie/$mediaId", params: { mediaId: item.id } });
    }
  };

  const hero = home?.hero;
  const continueWatching = home?.continueWatching ?? [];
  const nextUp = home?.nextUp ?? [];
  const recentMovies = home?.recentlyAddedMovies ?? [];
  const recentSeries = home?.recentlyAddedSeries ?? [];
  const topRated = home?.topRated ?? [];

  const isEmpty =
    !isLoading &&
    !hero &&
    continueWatching.length === 0 &&
    nextUp.length === 0 &&
    recentMovies.length === 0 &&
    recentSeries.length === 0 &&
    topRated.length === 0;

  if (isLoading) {
    return (
      <div className="p-6 md:p-10 space-y-8 animate-pulse">
        <div className="h-[340px] md:h-[460px] rounded-3xl bg-[#09090B] border border-white/[0.06]" />
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-4">
          {Array.from({ length: 6 }).map((_, i) => (
            <div key={i} className="aspect-[2/3] rounded-2xl bg-[#09090B]" />
          ))}
        </div>
      </div>
    );
  }

  if (isEmpty) {
    return (
      <div className="min-h-[75vh] flex items-center justify-center p-6 md:p-10">
        <div className="max-w-lg w-full p-8 rounded-3xl bg-[#09090B] border border-white/[0.1] text-center space-y-5">
          <div
            style={{ backgroundColor: accent }}
            className="w-12 h-12 mx-auto rounded-2xl text-black flex items-center justify-center"
          >
            <Sparkles className="w-6 h-6" />
          </div>
          <div className="space-y-1.5">
            <h1 className="text-xl font-bold">Your AETHER Library is Ready</h1>
            <p className="text-xs text-white/55 leading-relaxed">
              Add a local media folder under Library Management or install a
              Stremio-compatible manifest add-on under Sources to start
              streaming in pure OLED black.
            </p>
          </div>
          <div className="flex flex-wrap items-center justify-center gap-3">
            <Button
              variant="accent"
              accentBg={accent}
              onClick={() => void navigate({ to: "/library-mgmt" })}
            >
              <FolderPlus className="w-4 h-4" /> Add Media Library
            </Button>
            <Button
              variant="glass"
              onClick={() => void navigate({ to: "/sources" })}
            >
              Configure Add-ons
            </Button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="pb-20">
      {/* FULL-BLEED CINEMATIC HERO */}
      {hero && (
        <section className="relative h-[380px] sm:h-[460px] lg:h-[520px] w-full overflow-hidden">
          <MediaArt
            src={hero.backdropUrl || hero.posterUrl}
            alt={hero.title}
            accentColor={hero.accentColor}
            aspect="backdrop"
            className="w-full h-full"
          />
          <div className="absolute inset-0 bg-gradient-to-r from-black via-black/65 to-transparent" />
          <div className="absolute inset-0 bg-gradient-to-t from-black via-black/25 to-transparent" />

          <div className="absolute inset-0 flex flex-col justify-end p-6 sm:p-10 lg:p-12 max-w-2xl">
            <div className="flex items-center flex-wrap gap-2 mb-3">
              <span className="px-2.5 py-0.5 rounded-full bg-white/10 backdrop-blur-md border border-white/15 font-mono text-[10px] uppercase tracking-wider text-white">
                Featured · {hero.kind === "movie" ? "Movie" : "Series"}
              </span>
              {hero.contentRating && (
                <span className="px-2 py-0.5 rounded-full bg-black/70 border border-white/15 font-mono text-[10px] text-white/80">
                  {hero.contentRating}
                </span>
              )}
              {typeof hero.rating === "number" && hero.rating > 0 && (
                <span className="font-mono text-xs text-white/85">
                  ★ {hero.rating.toFixed(1)}
                </span>
              )}
              {hero.releaseYear && (
                <span className="font-mono text-xs text-white/55">
                  {hero.releaseYear}
                </span>
              )}
            </div>

            <h1 className="text-3xl sm:text-5xl font-bold tracking-tight leading-[1.06] mb-3">
              {hero.title}
            </h1>
            {hero.overview && (
              <p className="text-xs sm:text-sm text-white/70 line-clamp-2 max-w-xl mb-6 leading-relaxed">
                {hero.overview}
              </p>
            )}

            <div className="flex flex-wrap items-center gap-3">
              <Button
                variant="accent"
                accentBg={accent}
                size="lg"
                onClick={() => void launchMedia(hero)}
              >
                <PlayFill className="w-4 h-4" /> Play Now
              </Button>
              <Button variant="glass" size="lg" onClick={() => openMedia(hero)}>
                Details &amp; Streams
              </Button>
              <Button
                variant="glass"
                size="icon"
                aria-label={
                  watchlistIds.has(hero.id)
                    ? "Remove from Watchlist"
                    : "Add to Watchlist"
                }
                onClick={() => toggleWatchlist.mutate(hero)}
              >
                {watchlistIds.has(hero.id) ? (
                  <BookmarkFill className="w-4 h-4" style={{ color: accent }} />
                ) : (
                  <Bookmark className="w-4 h-4" />
                )}
              </Button>
            </div>
          </div>
        </section>
      )}

      <div className="px-6 sm:px-10 lg:px-12 space-y-10 mt-6">
        {/* CONTINUE WATCHING */}
        {continueWatching.length > 0 && (
          <section className="space-y-4">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold tracking-tight">
                Continue Watching
              </h2>
              <button
                type="button"
                onClick={() => void navigate({ to: "/continue" })}
                className="text-xs text-white/45 hover:text-white flex items-center gap-1 cursor-pointer"
              >
                View All <ChevronRight className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
              {continueWatching.slice(0, 6).map((cw) => {
                const pct =
                  cw.progress.durationSeconds > 0
                    ? Math.min(
                        100,
                        Math.round(
                          (cw.progress.positionSeconds /
                            cw.progress.durationSeconds) *
                            100,
                        ),
                      )
                    : 0;
                const remainingMin = Math.max(
                  1,
                  Math.round(
                    (cw.progress.durationSeconds -
                      cw.progress.positionSeconds) /
                      60,
                  ),
                );
                return (
                  <div
                    key={`${cw.media.id}-${cw.episode?.id ?? "movie"}`}
                    onClick={() =>
                      void launchMedia(cw.media, {
                        episode: cw.episode,
                        startPositionSeconds: cw.progress.positionSeconds,
                      })
                    }
                    className="group relative rounded-2xl overflow-hidden bg-[#09090B] border border-white/[0.08] hover:border-white/[0.22] transition-all duration-300 cursor-pointer"
                  >
                    <div className="relative aspect-[16/9] overflow-hidden">
                      <MediaArt
                        src={
                          cw.episode?.stillUrl ||
                          cw.media.backdropUrl ||
                          cw.media.posterUrl
                        }
                        alt={cw.media.title}
                        accentColor={cw.media.accentColor}
                        aspect="backdrop"
                        className="w-full h-full group-hover:scale-105 transition-transform duration-500"
                      />
                      <div className="absolute inset-0 bg-gradient-to-t from-black via-black/30 to-transparent" />
                      <div className="absolute inset-0 flex items-center justify-center opacity-0 group-hover:opacity-100 transition-opacity">
                        <div className="w-11 h-11 rounded-full bg-white text-black flex items-center justify-center shadow-2xl">
                          <PlayFill className="w-4 h-4 ml-0.5" />
                        </div>
                      </div>
                      <div className="absolute bottom-3 left-3.5 right-3.5 flex items-end justify-between gap-2">
                        <div className="min-w-0">
                          <div className="text-xs font-semibold truncate">
                            {cw.media.title}
                          </div>
                          <div className="font-mono text-[10px] text-white/60 truncate">
                            {cw.episode
                              ? `S${String(cw.episode.seasonNumber).padStart(2, "0")}E${String(cw.episode.episodeNumber).padStart(2, "0")} · ${cw.episode.title}`
                              : `${remainingMin}m remaining`}
                          </div>
                        </div>
                        <span className="font-mono text-[10px] text-white/75 shrink-0">
                          {pct}%
                        </span>
                      </div>
                    </div>
                    <div className="h-1 w-full bg-white/10">
                      <div
                        style={{ width: `${pct}%`, backgroundColor: accent }}
                        className="h-full transition-all"
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        )}

        {/* NEXT UP */}
        {nextUp.length > 0 && (
          <section className="space-y-4">
            <h2 className="text-sm font-semibold tracking-tight">Next Up</h2>
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
              {nextUp.slice(0, 8).map((n) => (
                <button
                  key={n.episode.id}
                  type="button"
                  onClick={() =>
                    void launchMedia(n.media, { episode: n.episode })
                  }
                  className="group text-left rounded-2xl overflow-hidden bg-[#09090B] border border-white/[0.08] hover:border-white/[0.22] transition-all cursor-pointer"
                >
                  <div className="relative aspect-[16/9] overflow-hidden">
                    <MediaArt
                      src={n.episode.stillUrl || n.media.backdropUrl}
                      alt={n.episode.title}
                      accentColor={n.media.accentColor}
                      aspect="still"
                      className="w-full h-full group-hover:scale-105 transition-transform duration-500"
                    />
                    <div className="absolute inset-0 bg-gradient-to-t from-black/80 via-transparent to-transparent" />
                    <span className="absolute top-2 left-2 px-2 py-0.5 rounded-md bg-black/80 font-mono text-[10px]">
                      S{String(n.episode.seasonNumber).padStart(2, "0")}E
                      {String(n.episode.episodeNumber).padStart(2, "0")}
                    </span>
                  </div>
                  <div className="p-3">
                    <div className="text-xs font-semibold truncate">
                      {n.media.title}
                    </div>
                    <div className="text-[11px] text-white/50 truncate">
                      {n.episode.title}
                    </div>
                  </div>
                </button>
              ))}
            </div>
          </section>
        )}

        {/* RECENTLY ADDED MOVIES */}
        {recentMovies.length > 0 && (
          <section className="space-y-4">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold tracking-tight">
                Recently Added Movies
              </h2>
              <button
                type="button"
                onClick={() => void navigate({ to: "/movies" })}
                className="text-xs text-white/45 hover:text-white flex items-center gap-1 cursor-pointer"
              >
                All Movies <ChevronRight className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
              {recentMovies.slice(0, 12).map((item) => (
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

        {/* RECENTLY ADDED SERIES */}
        {recentSeries.length > 0 && (
          <section className="space-y-4">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold tracking-tight">
                Recently Added Series
              </h2>
              <button
                type="button"
                onClick={() => void navigate({ to: "/tv" })}
                className="text-xs text-white/45 hover:text-white flex items-center gap-1 cursor-pointer"
              >
                All TV &amp; Anime <ChevronRight className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
              {recentSeries.slice(0, 12).map((item) => (
                <PosterCard key={item.id} item={item} onOpen={openMedia} />
              ))}
            </div>
          </section>
        )}

        {/* TOP RATED */}
        {topRated.length > 0 && (
          <section className="space-y-4">
            <h2 className="text-sm font-semibold tracking-tight">Top Rated</h2>
            <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
              {topRated.slice(0, 12).map((item) => (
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
      </div>
    </div>
  );
}
