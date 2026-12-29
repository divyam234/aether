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
import {
  $api,
  api,
  extractErrorMessage,
  type Episode,
  type MediaItem,
} from "@/api/client";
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
  BaseButton,
  Button,
  EmptyState,
  FilterPill,
  ProgressBar,
  Surface,
  SwapLabel,
  Tooltip,
  TooltipProvider,
} from "@/components/ui/primitives";

type ActiveSeriesDialog =
  | { kind: "edit" }
  | { kind: "identify" }
  | { kind: "person"; personId: string }
  | { kind: "delete" }
  | { kind: "streams"; episode: Episode; startPositionSeconds?: number }
  | { kind: "trailer" }
  | null;

export function SeriesDetailPage({ mediaId }: { mediaId: string }) {
  const openMedia = useOpenMedia();
  const { openCatalogItem } = useMaterializeCatalog();
  const queryClient = useQueryClient();
  const user = useStore(appStore, (s) => s.user);
  const { watchlistIds, toggleWatchlist } = useWatchlist();
  const [selectedSeasonNum, setSelectedSeasonNum] = useState<number | null>(
    null,
  );
  const [activeDialog, setActiveDialog] = useState<ActiveSeriesDialog>(null);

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

  const markEpisodePlayed = useMutation({
    mutationFn: async ({
      episodeId,
      played,
    }: {
      episodeId: string;
      played: boolean;
    }) => {
      const { error } = await api.POST("/playback/played", {
        body: { mediaItemId: mediaId, episodeId, played },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Updated episode watch status");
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

  const { item, seasons, credits, networks, creators, videos } = detail;
  const activeSeason =
    seasons.find((s) => s.seasonNumber === selectedSeasonNum) ??
    seasons[0] ??
    null;
  const episodes: Episode[] = activeSeason?.episodes ?? [];
  const allEpisodes: Episode[] = seasons.flatMap((s) => s.episodes);

  let heroEpisode: Episode | null = null;
  let heroResumePos = 0;
  let latestInProgressAt = "";
  for (const ep of allEpisodes) {
    if (
      ep.progress &&
      !ep.progress.completed &&
      ep.progress.positionSeconds > 10
    ) {
      if (!latestInProgressAt || ep.progress.updatedAt > latestInProgressAt) {
        latestInProgressAt = ep.progress.updatedAt;
        heroEpisode = ep;
        heroResumePos = ep.progress.positionSeconds;
      }
    }
  }
  if (!heroEpisode) {
    let lastWatchedIdx = -1;
    allEpisodes.forEach((ep, idx) => {
      if (ep.progress?.completed) lastWatchedIdx = idx;
    });
    if (lastWatchedIdx >= 0 && lastWatchedIdx + 1 < allEpisodes.length) {
      heroEpisode = allEpisodes[lastWatchedIdx + 1];
    } else {
      heroEpisode = episodes[0] ?? allEpisodes[0] ?? null;
    }
  }

  const originalLanguage = formatLanguageName(detail.originalLanguage);
  const votesLabel = formatVoteCount(detail.voteCount);
  const showOriginalTitle =
    Boolean(item.originalTitle) &&
    item.originalTitle?.trim().toLowerCase() !==
      item.title.trim().toLowerCase();
  const studioOrNetwork =
    networks.length > 0 ? networks.slice(0, 3) : item.studios.slice(0, 3);
  const heroMetaParts: string[] = [];
  if (creators.length > 0) {
    heroMetaParts.push(`Created by ${creators.slice(0, 2).join(", ")}`);
  }
  if (studioOrNetwork.length > 0) {
    heroMetaParts.push(studioOrNetwork.join(" · "));
  }
  const similar: MediaItem[] = similarData ?? [];
  const inWatchlist = watchlistIds.has(mediaId);

  return (
    <TooltipProvider>
      <div className="pb-20">
        {/* HERO */}
        <div className="relative min-h-[420px] sm:min-h-[460px] flex items-end overflow-hidden">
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

              <div className="flex-1 max-w-2xl space-y-3">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-mono tabular-nums text-xs text-ink-muted">
                    {item.releaseYear ?? "—"} · {seasons.length}{" "}
                    {seasons.length === 1 ? "Season" : "Seasons"}
                  </span>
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
                {heroMetaParts.length > 0 && (
                  <p className="font-mono text-[10px] text-ink-subtle">
                    {heroMetaParts.join(" · ")}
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
                  {heroEpisode && (
                    <Button
                      variant="accent"
                      size="lg"
                      data-testid="series-play-btn"
                      onClick={() =>
                        setActiveDialog({
                          kind: "streams",
                          episode: heroEpisode,
                          startPositionSeconds: heroResumePos,
                        })
                      }
                    >
                      <PlayFill className="w-4 h-4" />{" "}
                      {heroResumePos > 10 ? "Resume" : "Play"} S
                      {String(heroEpisode.seasonNumber).padStart(2, "0")}E
                      {String(heroEpisode.episodeNumber).padStart(2, "0")}
                    </Button>
                  )}

                  {videos.length > 0 && (
                    <Button
                      variant="glass"
                      data-testid="series-trailer-btn"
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

        {/* SEASONS, EPISODES, CAST, SIMILAR */}
        <div className="px-6 sm:px-10 lg:px-12 space-y-10 mt-6">
          <section className="space-y-6">
            {seasons.length > 0 && (
              <div className="space-y-3">
                <div className="flex items-center gap-2 overflow-x-auto no-scrollbar h-9">
                  {seasons.map((s) => (
                    <FilterPill
                      key={s.id}
                      active={activeSeason?.id === s.id}
                      onClick={() => setSelectedSeasonNum(s.seasonNumber)}
                      className="px-4"
                    >
                      {s.title || `Season ${s.seasonNumber}`}
                      <span className="font-mono tabular-nums text-[10px] opacity-60 ml-1.5">
                        {s.episodes.length}
                      </span>
                    </FilterPill>
                  ))}
                </div>
                {activeSeason?.overview && (
                  <p className="text-xs text-ink-muted max-w-3xl leading-relaxed">
                    {activeSeason.overview}
                  </p>
                )}
              </div>
            )}

            {episodes.length === 0 ? (
              <EmptyState
                className="p-10"
                message="No episodes indexed for this season yet."
              />
            ) : (
              <div className="space-y-3">
                {episodes.map((ep) => {
                  const firstFile = ep.files[0];
                  const isCompleted = Boolean(ep.progress?.completed);
                  const resumePos =
                    ep.progress &&
                    !ep.progress.completed &&
                    ep.progress.positionSeconds > 10
                      ? ep.progress.positionSeconds
                      : 0;
                  const pct =
                    ep.progress &&
                    !ep.progress.completed &&
                    ep.progress.durationSeconds > 0
                      ? Math.min(
                          100,
                          Math.round(
                            (ep.progress.positionSeconds /
                              ep.progress.durationSeconds) *
                              100,
                          ),
                        )
                      : 0;
                  return (
                    <Surface
                      key={ep.id}
                      variant="card"
                      radius="2xl"
                      padding="none"
                      interactive
                      className="group relative p-3.5 flex flex-col sm:flex-row items-start sm:items-center gap-4"
                    >
                      <div className="relative w-full sm:w-44 aspect-[16/9] rounded-xl overflow-hidden shrink-0 pointer-events-none">
                        <MediaArt
                          src={
                            ep.stillUrl ||
                            firstFile?.thumbnailUrl ||
                            item.backdropUrl
                          }
                          alt={ep.title}
                          accentColor={item.accentColor}
                          aspect="still"
                          className="aether-media-zoom w-full h-full"
                        />
                        <div className="aether-play-overlay absolute inset-0 bg-canvas/35 flex items-center justify-center">
                          <div className="aether-play-badge w-9 h-9 rounded-full bg-ink text-canvas flex items-center justify-center shadow-elevated">
                            <PlayFill className="w-3.5 h-3.5 ml-0.5" />
                          </div>
                        </div>
                        {pct > 0 && resumePos > 0 && (
                          <div className="absolute inset-x-0 bottom-0 p-1.5 bg-gradient-to-t from-canvas/85 to-transparent">
                            <ProgressBar
                              value={pct}
                              size="sm"
                              ariaLabel={`${ep.title} progress`}
                            />
                          </div>
                        )}
                      </div>
                      <div className="flex-1 min-w-0 space-y-1 pointer-events-none">
                        <div className="flex items-center gap-2 min-w-0">
                          <span className="font-mono tabular-nums text-[11px] text-ink-subtle shrink-0">
                            E{String(ep.episodeNumber).padStart(2, "0")}
                          </span>
                          <span className="text-sm font-semibold truncate">
                            {ep.title}
                          </span>
                          {isCompleted && (
                            <Badge
                              tone="success"
                              shape="tag"
                              mono
                              className="shrink-0"
                            >
                              Watched
                            </Badge>
                          )}
                        </div>
                        {ep.overview && (
                          <p className="text-xs text-ink-muted line-clamp-2">
                            {ep.overview}
                          </p>
                        )}
                        <div className="font-mono tabular-nums text-[10px] text-ink-faint">
                          {[
                            ep.airDate
                              ? new Date(`${ep.airDate}T00:00:00`).toLocaleDateString(
                                  undefined,
                                  {
                                    month: "short",
                                    day: "numeric",
                                    year: "numeric",
                                  },
                                )
                              : null,
                            ep.runtimeSeconds
                              ? `${Math.round(ep.runtimeSeconds / 60)} min`
                              : null,
                            firstFile?.resolution ?? null,
                            firstFile?.video.codec
                              ? firstFile.video.codec.toUpperCase()
                              : null,
                          ]
                            .filter(Boolean)
                            .join(" · ") || "—"}
                        </div>
                      </div>
                      <BaseButton
                        type="button"
                        aria-label={`${resumePos > 0 ? "Resume" : "Play"} episode ${ep.episodeNumber}: ${ep.title}`}
                        onClick={() =>
                          setActiveDialog({
                            kind: "streams",
                            episode: ep,
                            startPositionSeconds: resumePos,
                          })
                        }
                        className="absolute inset-0 z-10 rounded-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-focus cursor-pointer"
                      />
                      <div className="relative z-20 flex items-center gap-2 shrink-0">
                        <Button
                          variant="ghost"
                          size="xs"
                          onClick={() =>
                            markEpisodePlayed.mutate({
                              episodeId: ep.id,
                              played: !isCompleted,
                            })
                          }
                        >
                          <Check className="w-3.5 h-3.5" />
                          <SwapLabel
                            active={isCompleted ? "Watched" : "Mark Watched"}
                            options={["Mark Watched", "Watched"]}
                          />
                        </Button>
                      </div>
                    </Surface>
                  );
                })}
              </div>
            )}
          </section>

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
            backTo="/tv"
            onClose={() => setActiveDialog(null)}
          />
        )}
        {activeDialog?.kind === "streams" && (
          <StreamPickerDialog
            item={item}
            episode={activeDialog.episode}
            startPositionSeconds={activeDialog.startPositionSeconds}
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
