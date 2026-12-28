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
  Sliders,
  TrashBin,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import {
  api,
  extractErrorMessage,
  type Episode,
  type MediaItem,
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
  Dialog,
  EmptyState,
  FilterPill,
  Surface,
  SwapLabel,
  Tooltip,
  TooltipProvider,
} from "@/components/ui/primitives";
import { buttonVariants } from "@/components/ui/variants";

type ActiveSeriesDialog =
  | { kind: "edit" }
  | { kind: "identify" }
  | { kind: "person"; personId: string }
  | { kind: "delete" }
  | { kind: "streams"; episode: Episode }
  | null;

function EpisodeStreamsDialog({
  item,
  episode,
  onClose,
}: {
  item: MediaItem;
  episode: Episode;
  onClose: () => void;
}) {
  const { launchMedia } = usePlaybackLauncher();
  const { data: streams = [], isLoading } = useQuery({
    queryKey: ["media", item.id, "streams", episode.id],
    queryFn: async () => {
      const { data } = await api.GET("/media/{mediaId}/streams", {
        params: {
          path: { mediaId: item.id },
          query: { episodeId: episode.id },
        },
      });
      return data?.streams ?? [];
    },
  });

  const code = `S${String(episode.seasonNumber).padStart(2, "0")}E${String(episode.episodeNumber).padStart(2, "0")}`;

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={`${code} · ${episode.title}`}
      description="Choose a local file, cached debrid stream, or add-on source."
      maxWidth="max-w-2xl"
    >
      {isLoading ? (
        <div className="space-y-3 min-h-[160px]">
          <div className="h-[66px] rounded-2xl aether-skeleton" />
          <div className="h-[66px] rounded-2xl aether-skeleton" />
        </div>
      ) : streams.length === 0 ? (
        <div className="py-6 text-xs text-ink-subtle text-center">
          No local files or add-on streams resolved for this episode yet.
        </div>
      ) : (
        <div className="max-h-96 overflow-y-auto pr-0.5">
          <StreamSourceGrid
            columns={1}
            streams={streams}
            onSelect={(st, forceRemux) => {
              onClose();
              void launchMedia(item, {
                episode,
                preferredStream: st,
                forceRemux,
              });
            }}
          />
        </div>
      )}
    </Dialog>
  );
}

export function SeriesDetailPage({ mediaId }: { mediaId: string }) {
  const navigate = useNavigate();
  const openMedia = useOpenMedia();
  const queryClient = useQueryClient();
  const user = useStore(appStore, (s) => s.user);
  const { launchMedia } = usePlaybackLauncher();
  const { watchlistIds, toggleWatchlist } = useWatchlist();
  const [selectedSeasonNum, setSelectedSeasonNum] = useState<number | null>(
    null,
  );
  const [activeDialog, setActiveDialog] = useState<ActiveSeriesDialog>(null);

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

  const { data: similarData } = useQuery({
    queryKey: ["media", mediaId, "similar"],
    queryFn: async () => {
      const { data } = await api.GET("/media/{mediaId}/similar", {
        params: { path: { mediaId } },
      });
      return data?.items ?? [];
    },
  });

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

  if (isLoading || !detail) {
    return (
      <div className="pb-20">
        <div className="aether-skeleton min-h-[380px] sm:min-h-[440px] w-full" />
        <div className="px-6 sm:px-10 lg:px-12 space-y-6 mt-6">
          <div className="flex items-center gap-2 h-9">
            <div className="h-8 w-24 rounded-full aether-skeleton" />
            <div className="h-8 w-24 rounded-full aether-skeleton" />
          </div>
          <div className="space-y-3">
            <div className="h-[116px] rounded-2xl aether-skeleton" />
            <div className="h-[116px] rounded-2xl aether-skeleton" />
            <div className="h-[116px] rounded-2xl aether-skeleton" />
          </div>
        </div>
      </div>
    );
  }

  const { item, seasons, credits } = detail;
  const activeSeason =
    seasons.find((s) => s.seasonNumber === selectedSeasonNum) ??
    seasons[0] ??
    null;
  const episodes: Episode[] = activeSeason?.episodes ?? [];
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
            <BaseButton
              type="button"
              onClick={() => void navigate({ to: "/tv" })}
              className="group inline-flex items-center gap-2 text-xs text-ink-muted hover:text-ink transition-colors duration-150 aether-press cursor-pointer"
            >
              <ArrowLeft className="w-4 h-4 aether-nudge-left" /> Back to TV
              &amp; Anime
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
                  {episodes[0] && (
                    <Button
                      variant="accent"
                      size="lg"
                      onClick={() =>
                        void launchMedia(item, { episode: episodes[0] })
                      }
                    >
                      <PlayFill className="w-4 h-4" /> Play S
                      {String(episodes[0].seasonNumber).padStart(2, "0")}E
                      {String(episodes[0].episodeNumber).padStart(2, "0")}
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
                      </div>
                      <div className="flex-1 min-w-0 space-y-1 pointer-events-none">
                        <div className="flex items-center gap-2">
                          <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                            E{String(ep.episodeNumber).padStart(2, "0")}
                          </span>
                          <span className="text-sm font-semibold truncate">
                            {ep.title}
                          </span>
                        </div>
                        {ep.overview && (
                          <p className="text-xs text-ink-muted line-clamp-2">
                            {ep.overview}
                          </p>
                        )}
                        <div className="font-mono tabular-nums text-[10px] text-ink-faint">
                          {ep.runtimeSeconds
                            ? `${Math.round(ep.runtimeSeconds / 60)} min`
                            : "—"}
                          {firstFile?.resolution
                            ? ` · ${firstFile.resolution}`
                            : ""}
                          {firstFile?.video.codec
                            ? ` · ${firstFile.video.codec.toUpperCase()}`
                            : ""}
                        </div>
                      </div>
                      <BaseButton
                        type="button"
                        aria-label={`Play episode ${ep.episodeNumber}: ${ep.title}`}
                        onClick={() => void launchMedia(item, { episode: ep })}
                        className="absolute inset-0 z-10 rounded-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-focus cursor-pointer"
                      />
                      <div className="relative z-20 flex items-center gap-2 shrink-0">
                        <Button
                          variant="surface"
                          size="xs"
                          onClick={() =>
                            setActiveDialog({ kind: "streams", episode: ep })
                          }
                        >
                          <Sliders className="w-3.5 h-3.5" /> Sources
                        </Button>
                        <Button
                          variant="ghost"
                          size="xs"
                          onClick={() =>
                            markEpisodePlayed.mutate({
                              episodeId: ep.id,
                              played: true,
                            })
                          }
                        >
                          <Check className="w-3.5 h-3.5" /> Mark Watched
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
            backTo="/tv"
            onClose={() => setActiveDialog(null)}
          />
        )}
        {activeDialog?.kind === "streams" && (
          <EpisodeStreamsDialog
            item={item}
            episode={activeDialog.episode}
            onClose={() => setActiveDialog(null)}
          />
        )}
      </div>
    </TooltipProvider>
  );
}
