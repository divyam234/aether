import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import {
  ArrowLeft,
  ArrowsRotateRight,
  Bookmark,
  BookmarkFill,
  Check,
  Magnifier,
  Pencil,
  PlayFill,
  TrashBin,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import {
  api,
  extractErrorMessage,
  type MediaItem,
  type StreamSource,
} from "@/api/client";
import { cn } from "@/lib/cn";
import { appStore } from "@/state/store";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { useWatchlist } from "@/hooks/useWatchlist";
import { MediaArt } from "@/components/media/MediaArt";
import {
  DeleteMediaDialog,
  EditMediaDialog,
  formatRuntime,
  IdentifyMediaDialog,
  MediaFeedbackButtons,
  PersonFilmographyDialog,
  StreamSourceGrid,
} from "@/components/media/MediaDetailShared";
import { PosterCard } from "@/components/media/PosterCard";
import {
  Badge,
  BaseButton,
  Button,
  Surface,
  SwapLabel,
  Tooltip,
  TooltipProvider,
} from "@/components/ui/primitives";
import { buttonVariants } from "@/components/ui/variants";

type ActiveMovieDialog =
  | { kind: "edit" }
  | { kind: "identify" }
  | { kind: "person"; personId: string }
  | { kind: "delete" }
  | null;

export function MovieDetailPage({ mediaId }: { mediaId: string }) {
  const navigate = useNavigate();
  const openMedia = useOpenMedia();
  const queryClient = useQueryClient();
  const user = useStore(appStore, (s) => s.user);
  const { launchMedia } = usePlaybackLauncher();
  const { watchlistIds, toggleWatchlist } = useWatchlist();
  const [activeDialog, setActiveDialog] = useState<ActiveMovieDialog>(null);

  const { data: detail, isLoading } = useQuery({
    queryKey: ["media", mediaId],
    queryFn: async () => {
      const { data, error } = await api.GET("/media/{mediaId}", {
        params: { path: { mediaId } },
      });
      if (error) throw error;
      return data;
    },
  });

  const { data: streamsData, isLoading: loadingStreams } = useQuery({
    queryKey: ["media", mediaId, "streams"],
    queryFn: async () => {
      const { data } = await api.GET("/media/{mediaId}/streams", {
        params: { path: { mediaId } },
      });
      return data?.streams ?? [];
    },
  });

  const { data: similarData } = useQuery({
    queryKey: ["media", mediaId, "similar"],
    queryFn: async () => {
      const { data } = await api.GET("/media/{mediaId}/similar", {
        params: { path: { mediaId } },
      });
      return data?.items ?? [];
    },
  });

  const markPlayed = useMutation({
    mutationFn: async (played: boolean) => {
      const { error } = await api.POST("/playback/played", {
        body: { mediaItemId: mediaId, played },
      });
      if (error) throw new Error(extractErrorMessage(error));
      return played;
    },
    onSuccess: (played) => {
      toast.success(played ? "Marked as watched" : "Marked as unwatched");
      void queryClient.invalidateQueries({ queryKey: ["media", mediaId] });
      void queryClient.invalidateQueries({ queryKey: ["home"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const refreshMetadata = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST("/media/{mediaId}/refresh", {
        params: { path: { mediaId } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Metadata refresh queued");
      void queryClient.invalidateQueries({ queryKey: ["media", mediaId] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  if (isLoading || !detail) {
    return (
      <div className="pb-20">
        <div className="aether-skeleton min-h-[420px] sm:min-h-[480px] w-full" />
        <div className="px-6 sm:px-10 lg:px-12 space-y-6 mt-6">
          <div className="h-5 w-36 rounded aether-skeleton" />
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div className="h-[66px] rounded-2xl aether-skeleton" />
            <div className="h-[66px] rounded-2xl aether-skeleton" />
          </div>
        </div>
      </div>
    );
  }

  const { item, credits, progress } = detail;
  const streams: StreamSource[] = streamsData ?? [];
  const similar: MediaItem[] = similarData ?? [];
  const inWatchlist = watchlistIds.has(mediaId);

  return (
    <TooltipProvider>
      <div className="pb-20">
        {/* HERO BACKDROP */}
        <div className="relative min-h-[420px] sm:min-h-[480px] flex items-end overflow-hidden">
          <MediaArt
            src={item.backdropUrl || item.posterUrl}
            alt={item.title}
            accentColor={item.accentColor}
            aspect="backdrop"
            className="absolute inset-0 w-full h-full"
          />
          <div className="absolute inset-0 bg-gradient-to-r from-canvas via-canvas/75 to-canvas/25" />
          <div className="absolute inset-0 bg-gradient-to-t from-canvas via-canvas/35 to-transparent" />

          <div className="relative z-10 w-full p-6 sm:p-10 lg:p-12 space-y-6">
            <BaseButton
              type="button"
              onClick={() => void navigate({ to: "/movies" })}
              className="group inline-flex items-center gap-2 text-xs text-ink-muted hover:text-ink transition-colors duration-150 aether-press cursor-pointer"
            >
              <ArrowLeft className="w-4 h-4 aether-nudge-left" /> Back to Movies
            </BaseButton>

            <div className="flex flex-col md:flex-row gap-6 md:gap-8 items-start md:items-end">
              <div className="hidden sm:block w-40 aspect-[2/3] rounded-2xl overflow-hidden border border-line-strong shadow-elevated shrink-0">
                <MediaArt
                  src={item.posterUrl}
                  alt={item.title}
                  accentColor={item.accentColor}
                  aspect="poster"
                  className="w-full h-full"
                />
              </div>

              <div className="flex-1 space-y-3 max-w-2xl">
                <div className="flex flex-wrap items-center gap-2">
                  {item.releaseYear && (
                    <span className="font-mono tabular-nums text-xs text-ink-muted">
                      {item.releaseYear}
                    </span>
                  )}
                  {item.runtimeSeconds && (
                    <span className="font-mono tabular-nums text-xs text-ink-muted">
                      · {formatRuntime(item.runtimeSeconds)}
                    </span>
                  )}
                  {item.contentRating && (
                    <Badge tone="glass" shape="tag" mono>
                      {item.contentRating}
                    </Badge>
                  )}
                  {typeof item.rating === "number" && item.rating > 0 && (
                    <span className="font-mono tabular-nums text-xs text-warning">
                      ★ {item.rating.toFixed(1)}
                    </span>
                  )}
                </div>

                <h1 className="text-3xl sm:text-5xl font-bold tracking-tight">
                  {item.title}
                </h1>
                {item.tagline && (
                  <p className="text-xs italic text-ink-muted">
                    {item.tagline}
                  </p>
                )}
                {item.overview && (
                  <p className="text-xs sm:text-sm text-ink-secondary leading-relaxed">
                    {item.overview}
                  </p>
                )}

                {item.genres.length > 0 && (
                  <div className="flex flex-wrap gap-1.5 pt-1">
                    {item.genres.map((g) => (
                      <Badge
                        key={g}
                        tone="neutral"
                        shape="pill"
                        className="text-[11px]"
                      >
                        {g}
                      </Badge>
                    ))}
                  </div>
                )}

                <div className="flex flex-wrap items-center gap-3 pt-2">
                  <Button
                    variant="accent"
                    size="lg"
                    onClick={() =>
                      void launchMedia(item, {
                        startPositionSeconds:
                          progress && !progress.completed
                            ? progress.positionSeconds
                            : 0,
                      })
                    }
                  >
                    <PlayFill className="w-4 h-4" />
                    {progress &&
                    !progress.completed &&
                    progress.positionSeconds > 10
                      ? "Resume"
                      : "Play"}
                  </Button>

                  <Button
                    variant="glass"
                    onClick={() => toggleWatchlist.mutate(mediaId)}
                  >
                    {inWatchlist ? (
                      <BookmarkFill className="w-4 h-4 text-accent" />
                    ) : (
                      <Bookmark className="w-4 h-4" />
                    )}
                    <SwapLabel
                      active={inWatchlist ? "In Watchlist" : "Watchlist"}
                      options={["Watchlist", "In Watchlist"]}
                    />
                  </Button>

                  <Button
                    variant="glass"
                    onClick={() => markPlayed.mutate(!progress?.completed)}
                  >
                    <Check className="w-4 h-4" />
                    <SwapLabel
                      active={progress?.completed ? "Watched" : "Mark Watched"}
                      options={["Mark Watched", "Watched"]}
                    />
                  </Button>

                  <MediaFeedbackButtons mediaId={mediaId} />

                  {user?.role === "admin" && (
                    <>
                      <Tooltip content="Queue metadata refresh from providers">
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => refreshMetadata.mutate()}
                        >
                          <ArrowsRotateRight className="w-3.5 h-3.5" /> Refresh
                        </Button>
                      </Tooltip>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setActiveDialog({ kind: "edit" })}
                      >
                        <Pencil className="w-3.5 h-3.5" /> Edit
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setActiveDialog({ kind: "identify" })}
                      >
                        <Magnifier className="w-3.5 h-3.5" /> Identify
                      </Button>
                      <Button
                        variant="danger"
                        size="sm"
                        onClick={() => setActiveDialog({ kind: "delete" })}
                      >
                        <TrashBin className="w-3.5 h-3.5" /> Delete
                      </Button>
                    </>
                  )}
                </div>
              </div>
            </div>
          </div>
        </div>

        {/* STREAMS + CAST + SIMILAR */}
        <div className="px-6 sm:px-10 lg:px-12 space-y-10 mt-6">
          {/* STREAM SOURCES */}
          <section className="space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold">Available Streams</h2>
              <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                {streams.length} sources
              </span>
            </div>
            {loadingStreams ? (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                <div className="h-[66px] rounded-2xl aether-skeleton" />
                <div className="h-[66px] rounded-2xl aether-skeleton" />
              </div>
            ) : streams.length === 0 ? (
              <Surface
                variant="card"
                radius="2xl"
                padding="md"
                className="text-xs text-ink-subtle"
              >
                No local files or add-on streams resolved for this title.
              </Surface>
            ) : (
              <StreamSourceGrid
                streams={streams}
                onSelect={(st, forceRemux) =>
                  void launchMedia(item, {
                    preferredStream: st,
                    forceRemux,
                  })
                }
              />
            )}
          </section>

          {/* CAST & CREW */}
          {credits.length > 0 && (
            <section className="space-y-3">
              <h2 className="text-sm font-semibold">Cast &amp; Crew</h2>
              <div className="grid grid-cols-2 sm:grid-cols-4 md:grid-cols-6 gap-3">
                {credits.slice(0, 12).map((c) => (
                  <BaseButton
                    key={`${c.person.id}-${c.order}`}
                    type="button"
                    onClick={() =>
                      setActiveDialog({ kind: "person", personId: c.person.id })
                    }
                    className={cn(
                      buttonVariants({ variant: "cardAction", size: "none" }),
                      "p-3 flex-col items-start gap-1.5 font-normal",
                    )}
                  >
                    <div className="text-xs font-semibold truncate w-full">
                      {c.person.name}
                    </div>
                    <div className="text-[11px] text-ink-subtle truncate w-full">
                      {c.characterName || c.role}
                    </div>
                  </BaseButton>
                ))}
              </div>
            </section>
          )}

          {/* SIMILAR TITLES */}
          {similar.length > 0 && (
            <section className="space-y-4">
              <h2 className="text-sm font-semibold">More Like This</h2>
              <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-6 gap-4">
                {similar.slice(0, 6).map((sim) => (
                  <PosterCard key={sim.id} item={sim} onOpen={openMedia} />
                ))}
              </div>
            </section>
          )}
        </div>

        {activeDialog?.kind === "edit" && (
          <EditMediaDialog item={item} onClose={() => setActiveDialog(null)} />
        )}

        {activeDialog?.kind === "identify" && (
          <IdentifyMediaDialog
            item={item}
            onClose={() => setActiveDialog(null)}
          />
        )}

        {activeDialog?.kind === "person" && (
          <PersonFilmographyDialog
            personId={activeDialog.personId}
            onClose={() => setActiveDialog(null)}
          />
        )}

        {activeDialog?.kind === "delete" && (
          <DeleteMediaDialog
            item={item}
            backTo="/movies"
            onClose={() => setActiveDialog(null)}
          />
        )}
      </div>
    </TooltipProvider>
  );
}
