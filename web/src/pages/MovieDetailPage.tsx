import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import {
  ArrowLeft,
  ArrowsRotateRight,
  ArrowUpRightFromSquare,
  Bookmark,
  BookmarkFill,
  Check,
  Cloud,
  HardDrive,
  Magnifier,
  Pencil,
  PlayFill,
  Thunderbolt,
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
import { PosterCard } from "@/components/media/PosterCard";
import {
  Badge,
  BaseButton,
  Button,
  Dialog,
  FormField,
  Input,
  Surface,
  SwapLabel,
  Textarea,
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

function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return "—";
  const gb = bytes / (1024 * 1024 * 1024);
  if (gb >= 1) return `${gb.toFixed(1)} GB`;
  return `${Math.round(bytes / (1024 * 1024))} MB`;
}

function formatRuntime(sec?: number): string {
  if (!sec || sec <= 0) return "";
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  return h > 0 ? `${h}h ${m}m` : `${m}m`;
}

function EditMediaDialog({
  item,
  onClose,
}: {
  item: MediaItem;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const [title, setTitle] = useState(item.title);
  const [overview, setOverview] = useState(item.overview ?? "");

  const saveEdit = useMutation({
    mutationFn: async () => {
      const { error } = await api.PATCH("/media/{mediaId}", {
        params: { path: { mediaId: item.id } },
        body: {
          title: title.trim() || undefined,
          overview: overview.trim() || undefined,
          metadataLocked: true,
        },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Metadata updated");
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["media", item.id] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="Edit Metadata"
      description="Updates are saved and locked against automatic scanner overwrites."
    >
      <div className="space-y-3">
        <FormField label="Title" htmlFor="edit-title">
          <Input
            id="edit-title"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
        </FormField>
        <FormField label="Overview" htmlFor="edit-overview">
          <Textarea
            id="edit-overview"
            rows={4}
            value={overview}
            onChange={(e) => setOverview(e.target.value)}
          />
        </FormField>
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="accent"
            size="sm"
            disabled={saveEdit.isPending}
            onClick={() => saveEdit.mutate()}
          >
            Save Changes
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

function IdentifyMediaDialog({
  item,
  onClose,
}: {
  item: MediaItem;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const [tmdbId, setTmdbId] = useState(item.externalIds?.tmdb ?? "");
  const [imdbId, setImdbId] = useState(item.externalIds?.imdb ?? "");
  const [query, setQuery] = useState(item.title);
  const [year, setYear] = useState(
    item.releaseYear ? String(item.releaseYear) : "",
  );

  const identifyMedia = useMutation({
    mutationFn: async () => {
      const yearNum = year.trim() ? Number(year.trim()) : undefined;
      const { error } = await api.POST("/media/{mediaId}/identify", {
        params: { path: { mediaId: item.id } },
        body: {
          tmdbId: tmdbId.trim() || undefined,
          imdbId: imdbId.trim() || undefined,
          query: query.trim() || undefined,
          year: Number.isFinite(yearNum) ? yearNum : undefined,
        },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Media identification updated");
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["media", item.id] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="Identify Media"
      description="Match this item against external metadata providers by ID or title."
    >
      <div className="space-y-3">
        <div className="grid grid-cols-2 gap-2.5">
          <FormField label="TMDB ID" htmlFor="id-tmdb">
            <Input
              id="id-tmdb"
              placeholder="e.g. 603"
              value={tmdbId}
              onChange={(e) => setTmdbId(e.target.value)}
            />
          </FormField>
          <FormField label="IMDb ID" htmlFor="id-imdb">
            <Input
              id="id-imdb"
              placeholder="e.g. tt0133093"
              value={imdbId}
              onChange={(e) => setImdbId(e.target.value)}
            />
          </FormField>
        </div>
        <div className="grid grid-cols-3 gap-2.5">
          <FormField
            label="Title Query"
            htmlFor="id-query"
            className="col-span-2"
          >
            <Input
              id="id-query"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </FormField>
          <FormField label="Year" htmlFor="id-year">
            <Input
              id="id-year"
              placeholder="1999"
              value={year}
              onChange={(e) => setYear(e.target.value)}
            />
          </FormField>
        </div>
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="accent"
            size="sm"
            disabled={identifyMedia.isPending}
            onClick={() => identifyMedia.mutate()}
          >
            Identify
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

function PersonFilmographyDialog({
  personId,
  onClose,
}: {
  personId: string;
  onClose: () => void;
}) {
  const openMedia = useOpenMedia();
  const { data: personDetail, isLoading } = useQuery({
    queryKey: ["person", personId],
    queryFn: async () => {
      const { data, error } = await api.GET("/people/{personId}", {
        params: { path: { personId } },
      });
      if (error) throw error;
      return data ?? null;
    },
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={personDetail?.person.name ?? "Cast & Crew"}
      description={personDetail?.person.bio ?? "Filmography in your library"}
    >
      {isLoading ? (
        <div className="min-h-[260px] grid grid-cols-2 sm:grid-cols-3 gap-3 pt-1">
          {(["p-sk-1", "p-sk-2", "p-sk-3"] as const).map((key) => (
            <div key={key} className="space-y-2">
              <div className="aspect-[2/3] rounded-2xl aether-skeleton" />
              <div className="h-4 w-3/4 rounded aether-skeleton" />
            </div>
          ))}
        </div>
      ) : personDetail && personDetail.credits.length > 0 ? (
        <div className="min-h-[260px] grid grid-cols-2 sm:grid-cols-3 gap-3 max-h-80 overflow-y-auto pt-1">
          {personDetail.credits.map((creditItem) => (
            <PosterCard
              key={creditItem.id}
              item={creditItem}
              onOpen={(m) => {
                onClose();
                openMedia(m);
              }}
            />
          ))}
        </div>
      ) : (
        <div className="min-h-[260px] py-4 text-xs text-ink-subtle">
          No other titles found in your library for this person.
        </div>
      )}
    </Dialog>
  );
}

function DeleteMediaDialog({
  item,
  onClose,
}: {
  item: MediaItem;
  onClose: () => void;
}) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const deleteMedia = useMutation({
    mutationFn: async () => {
      const { error } = await api.DELETE("/media/{mediaId}", {
        params: { path: { mediaId: item.id } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Media item deleted");
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["media"] });
      void queryClient.invalidateQueries({ queryKey: ["home"] });
      void navigate({ to: "/movies" });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="Delete Media Item"
      description={`Remove "${item.title}" from the AETHER catalog? Underlying files on disk are not erased.`}
    >
      <div className="flex justify-end gap-2 pt-2">
        <Button variant="ghost" size="sm" onClick={onClose}>
          Cancel
        </Button>
        <Button
          variant="danger"
          size="sm"
          disabled={deleteMedia.isPending}
          onClick={() => deleteMedia.mutate()}
        >
          Delete Item
        </Button>
      </div>
    </Dialog>
  );
}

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
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                {streams.map((st) => (
                  <Surface
                    key={st.id}
                    variant="card"
                    radius="2xl"
                    padding="none"
                    interactive
                    className="relative p-4 flex items-center justify-between gap-4"
                  >
                    <BaseButton
                      type="button"
                      aria-label={`Play ${st.title}`}
                      onClick={() =>
                        void launchMedia(item, { preferredStream: st })
                      }
                      className="absolute inset-0 z-10 rounded-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-focus cursor-pointer"
                    />
                    <div className="flex items-center gap-3 min-w-0 pointer-events-none">
                      <div
                        className={cn(
                          "w-9 h-9 rounded-xl flex items-center justify-center shrink-0",
                          st.origin === "local"
                            ? "bg-success-soft text-success"
                            : st.origin === "debrid"
                              ? "bg-warning-soft text-warning"
                              : st.playbackMode === "external"
                                ? "bg-surface-hover text-ink-secondary"
                                : "bg-info-soft text-info",
                        )}
                      >
                        {st.origin === "local" ? (
                          <HardDrive className="w-4 h-4" />
                        ) : st.origin === "debrid" ? (
                          <Thunderbolt className="w-4 h-4" />
                        ) : st.playbackMode === "external" ? (
                          <ArrowUpRightFromSquare className="w-4 h-4" />
                        ) : (
                          <Cloud className="w-4 h-4" />
                        )}
                      </div>
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-1.5 min-w-0">
                          <span className="text-xs font-semibold truncate">
                            {st.title}
                          </span>
                          {st.origin === "debrid" && st.cached === true && (
                            <Badge tone="success" shape="tag" mono>
                              Cached
                            </Badge>
                          )}
                          {st.origin === "debrid" && st.cached === false && (
                            <Badge tone="warning" shape="tag" mono>
                              Uncached
                            </Badge>
                          )}
                          {st.origin === "debrid" &&
                            st.cached === undefined && (
                              <Badge tone="warning" shape="tag" mono>
                                Debrid
                              </Badge>
                            )}
                          {st.playbackMode === "remux" && (
                            <Badge tone="info" shape="tag" mono>
                              Remux
                            </Badge>
                          )}
                        </div>
                        <div className="font-mono tabular-nums text-[10px] text-ink-subtle truncate">
                          {st.providerName} · {st.resolution || "Auto"} ·{" "}
                          {st.videoCodec || st.container || "Stream"} ·{" "}
                          {st.playbackMode} · {formatBytes(st.fileSize)}
                        </div>
                      </div>
                    </div>
                    <div className="flex items-center gap-2 shrink-0">
                      {st.remuxUrl &&
                        st.playbackMode !== "remux" &&
                        st.playbackMode !== "external" && (
                          <Button
                            variant="ghost"
                            size="xs"
                            className="relative z-20 shrink-0"
                            onClick={() =>
                              void launchMedia(item, {
                                preferredStream: st,
                                forceRemux: true,
                              })
                            }
                          >
                            Remux
                          </Button>
                        )}
                      <Badge
                        tone="glass"
                        shape="pill"
                        mono
                        className="shrink-0 pointer-events-none"
                      >
                        {st.playbackMode === "external" ? "Open" : "Play"}
                      </Badge>
                    </div>
                  </Surface>
                ))}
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
            onClose={() => setActiveDialog(null)}
          />
        )}
      </div>
    </TooltipProvider>
  );
}
