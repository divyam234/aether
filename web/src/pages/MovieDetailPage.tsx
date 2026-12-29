import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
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
  Video,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import { $api, api, extractErrorMessage, type MediaItem } from "@/api/client";
import { appStore } from "@/state/store";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { useWatchlist } from "@/hooks/useWatchlist";
import { MediaArt } from "@/components/media/MediaArt";
import {
  CastCrewGrid,
  DeleteMediaDialog,
  EditMediaDialog,
  formatLanguageName,
  formatRuntime,
  formatVoteCount,
  HeroTitleLogo,
  IdentifyMediaDialog,
  MediaFeedbackButtons,
  PersonFilmographyDialog,
  StatusBadge,
  TrailerDialog,
} from "@/components/media/MediaDetailShared";
import { StreamPickerDialog } from "@/components/media/StreamPickerDialog";
import { PosterCard } from "@/components/media/PosterCard";
import {
  Badge,
  Button,
  SwapLabel,
  Tooltip,
  TooltipProvider,
} from "@/components/ui/primitives";

type ActiveMovieDialog =
  | { kind: "edit" }
  | { kind: "identify" }
  | { kind: "person"; personId: string }
  | { kind: "delete" }
  | { kind: "streams" }
  | { kind: "trailer" }
  | null;

export function MovieDetailPage({ mediaId }: { mediaId: string }) {
  const openMedia = useOpenMedia();
  const { openCatalogItem } = useMaterializeCatalog();
  const queryClient = useQueryClient();
  const user = useStore(appStore, (s) => s.user);
  const { watchlistIds, toggleWatchlist } = useWatchlist();
  const [activeDialog, setActiveDialog] = useState<ActiveMovieDialog>(null);

  const { data: detail } = $api.useSuspenseQuery("get", "/media/{mediaId}", {
    params: { path: { mediaId } },
  });

  const { data: similarRes } = $api.useSuspenseQuery(
    "get",
    "/media/{mediaId}/similar",
    {
      params: { path: { mediaId }, query: { limit: 12 } },
    },
  );
  const similarData = similarRes.items;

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

  const { item, credits, progress, videos } = detail;
  const originalLanguage = formatLanguageName(detail.originalLanguage);
  const votesLabel = formatVoteCount(detail.voteCount);
  const showOriginalTitle =
    Boolean(item.originalTitle) &&
    item.originalTitle?.trim().toLowerCase() !==
      item.title.trim().toLowerCase();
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
            <Link
              to="/"
              className="group inline-flex items-center gap-2 text-xs text-ink-muted hover:text-ink transition-colors duration-150 aether-press cursor-pointer"
            >
              <ArrowLeft className="w-4 h-4 aether-nudge-left" /> Back to Home
            </Link>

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
                      {votesLabel ? (
                        <span className="text-ink-subtle ml-1">
                          ({votesLabel})
                        </span>
                      ) : null}
                    </span>
                  )}
                  <StatusBadge status={detail.status} />
                  {originalLanguage && (
                    <span className="font-mono text-[11px] text-ink-muted">
                      {originalLanguage}
                    </span>
                  )}
                </div>

                <HeroTitleLogo title={item.title} logoUrl={detail.logoUrl} />
                {showOriginalTitle && (
                  <p className="text-xs text-ink-subtle">
                    {item.originalTitle}
                  </p>
                )}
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
                {item.studios.length > 0 && (
                  <p className="font-mono text-[10px] text-ink-subtle">
                    {item.studios.slice(0, 3).join(" · ")}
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
                    data-testid="movie-play-btn"
                    onClick={() => setActiveDialog({ kind: "streams" })}
                  >
                    <PlayFill className="w-4 h-4" />
                    {progress &&
                    !progress.completed &&
                    progress.positionSeconds > 10
                      ? "Resume"
                      : "Play"}
                  </Button>

                  {videos.length > 0 && (
                    <Button
                      variant="glass"
                      data-testid="movie-trailer-btn"
                      onClick={() => setActiveDialog({ kind: "trailer" })}
                    >
                      <Video className="w-4 h-4" /> Trailer
                    </Button>
                  )}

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

        {/* CAST + SIMILAR */}
        <div className="px-6 sm:px-10 lg:px-12 space-y-10 mt-6">
          {/* CAST & CREW */}
          {credits.length > 0 && (
            <section className="space-y-3">
              <h2 className="text-sm font-semibold">Cast &amp; Crew</h2>
              <CastCrewGrid
                credits={credits}
                onSelectPerson={(personId) =>
                  setActiveDialog({ kind: "person", personId })
                }
              />
            </section>
          )}

          {/* SIMILAR TITLES */}
          {similar.length > 0 && (
            <section className="space-y-4">
              <h2 className="text-sm font-semibold">More Like This</h2>
              <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-6 gap-4">
                {similar.slice(0, 12).map((sim) => (
                  <PosterCard
                    key={sim.id}
                    item={sim}
                    onOpen={(m) => {
                      if (m.externalIds?.tmdb || m.externalIds?.imdb) {
                        void openCatalogItem({
                          id: m.externalIds.tmdb
                            ? `tmdb:${m.kind}:${m.externalIds.tmdb}`
                            : m.id,
                          kind: m.kind,
                          title: m.title,
                          overview: m.overview,
                          posterUrl: m.posterUrl,
                          backdropUrl: m.backdropUrl,
                          releaseYear: m.releaseYear,
                          rating: m.rating,
                          genres: m.genres,
                          externalIds: m.externalIds,
                        });
                      } else {
                        openMedia(m);
                      }
                    }}
                  />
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
            personName={
              credits.find((c) => c.person.id === activeDialog.personId)?.person
                .name
            }
            profileUrl={
              credits.find((c) => c.person.id === activeDialog.personId)?.person
                .profileUrl
            }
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

        {activeDialog?.kind === "streams" && (
          <StreamPickerDialog
            item={item}
            startPositionSeconds={
              progress && !progress.completed ? progress.positionSeconds : 0
            }
            onClose={() => setActiveDialog(null)}
          />
        )}

        {activeDialog?.kind === "trailer" && videos.length > 0 && (
          <TrailerDialog
            title={item.title}
            videos={videos}
            onClose={() => setActiveDialog(null)}
          />
        )}
      </div>
    </TooltipProvider>
  );
}
