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
  Cloud,
  HardDrive,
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
import { appStore } from "@/state/store";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { MediaArt } from "@/components/media/MediaArt";
import { PosterCard } from "@/components/media/PosterCard";
import { AmoledDialog, Button, Input } from "@/components/ui/primitives";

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

export function MovieDetailPage({ mediaId }: { mediaId: string }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const accent = useStore(appStore, (s) => s.accent);
  const user = useStore(appStore, (s) => s.user);
  const { launchMedia } = usePlaybackLauncher();

  const [editOpen, setEditOpen] = useState(false);
  const [editTitle, setEditTitle] = useState("");
  const [editOverview, setEditOverview] = useState("");
  const [selectedPersonId, setSelectedPersonId] = useState<string | null>(null);
  const [identifyOpen, setIdentifyOpen] = useState(false);
  const [idTmdb, setIdTmdb] = useState("");
  const [idImdb, setIdImdb] = useState("");
  const [idQuery, setIdQuery] = useState("");
  const [idYear, setIdYear] = useState("");
  const [deleteOpen, setDeleteOpen] = useState(false);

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

  const { data: streamsData } = useQuery({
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

  const { data: collections = [] } = useQuery({
    queryKey: ["collections"],
    queryFn: async () => {
      const { data } = await api.GET("/collections");
      return data?.items ?? [];
    },
  });

  const watchlistCol = collections.find((c) => c.kind === "watchlist");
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

  const inWatchlist = (watchlistDetail?.items ?? []).some(
    (i) => i.id === mediaId,
  );

  const toggleWatchlist = useMutation({
    mutationFn: async () => {
      let targetId = watchlistCol?.id;
      if (!targetId) {
        const created = await api.POST("/collections", {
          body: { name: "Watchlist", kind: "watchlist" },
        });
        if (created.error || !created.data)
          throw new Error(extractErrorMessage(created.error));
        targetId = created.data.id;
      }
      if (inWatchlist) {
        const { error } = await api.DELETE(
          "/collections/{collectionId}/items/{mediaItemId}",
          {
            params: { path: { collectionId: targetId, mediaItemId: mediaId } },
          },
        );
        if (error) throw new Error(extractErrorMessage(error));
        return false;
      }
      const { error } = await api.POST("/collections/{collectionId}/items", {
        body: { mediaItemId: mediaId },
        params: { path: { collectionId: targetId } },
      });
      if (error) throw new Error(extractErrorMessage(error));
      return true;
    },
    onSuccess: (added) => {
      toast.success(added ? "Added to Watchlist" : "Removed from Watchlist");
      void queryClient.invalidateQueries({ queryKey: ["collections"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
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

  const saveEdit = useMutation({
    mutationFn: async () => {
      const { error } = await api.PATCH("/media/{mediaId}", {
        params: { path: { mediaId } },
        body: {
          title: editTitle.trim() || undefined,
          overview: editOverview.trim() || undefined,
          metadataLocked: true,
        },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Metadata updated");
      setEditOpen(false);
      void queryClient.invalidateQueries({ queryKey: ["media", mediaId] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const { data: personDetail, isLoading: personLoading } = useQuery({
    queryKey: ["person", selectedPersonId],
    queryFn: async () => {
      if (!selectedPersonId) return null;
      const { data, error } = await api.GET("/people/{personId}", {
        params: { path: { personId: selectedPersonId } },
      });
      if (error) throw error;
      return data ?? null;
    },
    enabled: !!selectedPersonId,
  });

  const identifyMedia = useMutation({
    mutationFn: async () => {
      const yearNum = idYear.trim() ? Number(idYear.trim()) : undefined;
      const { error } = await api.POST("/media/{mediaId}/identify", {
        params: { path: { mediaId } },
        body: {
          tmdbId: idTmdb.trim() || undefined,
          imdbId: idImdb.trim() || undefined,
          query: idQuery.trim() || undefined,
          year: Number.isFinite(yearNum) ? yearNum : undefined,
        },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Media identification updated");
      setIdentifyOpen(false);
      void queryClient.invalidateQueries({ queryKey: ["media", mediaId] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const deleteMedia = useMutation({
    mutationFn: async () => {
      const { error } = await api.DELETE("/media/{mediaId}", {
        params: { path: { mediaId } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Media item deleted");
      setDeleteOpen(false);
      void queryClient.invalidateQueries({ queryKey: ["media"] });
      void queryClient.invalidateQueries({ queryKey: ["home"] });
      void navigate({ to: "/movies" });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  if (isLoading || !detail) {
    return (
      <div className="p-8 space-y-6 animate-pulse">
        <div className="h-[340px] rounded-3xl bg-[#09090B]" />
        <div className="h-40 rounded-3xl bg-[#09090B]" />
      </div>
    );
  }

  const { item, credits, progress } = detail;
  const streams: StreamSource[] = streamsData ?? [];
  const similar: MediaItem[] = similarData ?? [];

  return (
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
        <div className="absolute inset-0 bg-gradient-to-r from-black via-black/75 to-black/25" />
        <div className="absolute inset-0 bg-gradient-to-t from-black via-black/35 to-transparent" />

        <div className="relative z-10 w-full p-6 sm:p-10 lg:p-12 space-y-6">
          <button
            type="button"
            onClick={() => void navigate({ to: "/movies" })}
            className="inline-flex items-center gap-2 text-xs text-white/60 hover:text-white cursor-pointer"
          >
            <ArrowLeft className="w-4 h-4" /> Back to Movies
          </button>

          <div className="flex flex-col md:flex-row gap-6 md:gap-8 items-start md:items-end">
            <div className="hidden sm:block w-40 aspect-[2/3] rounded-2xl overflow-hidden border border-white/[0.14] shadow-2xl shrink-0">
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
                  <span className="font-mono text-xs text-white/65">
                    {item.releaseYear}
                  </span>
                )}
                {item.runtimeSeconds && (
                  <span className="font-mono text-xs text-white/55">
                    · {formatRuntime(item.runtimeSeconds)}
                  </span>
                )}
                {item.contentRating && (
                  <span className="px-2 py-0.5 rounded-md bg-white/10 border border-white/15 font-mono text-[10px]">
                    {item.contentRating}
                  </span>
                )}
                {typeof item.rating === "number" && item.rating > 0 && (
                  <span className="font-mono text-xs text-amber-300">
                    ★ {item.rating.toFixed(1)}
                  </span>
                )}
              </div>

              <h1 className="text-3xl sm:text-5xl font-bold tracking-tight">
                {item.title}
              </h1>
              {item.tagline && (
                <p className="text-xs italic text-white/55">{item.tagline}</p>
              )}
              {item.overview && (
                <p className="text-xs sm:text-sm text-white/75 leading-relaxed">
                  {item.overview}
                </p>
              )}

              {item.genres.length > 0 && (
                <div className="flex flex-wrap gap-1.5 pt-1">
                  {item.genres.map((g) => (
                    <span
                      key={g}
                      className="px-2.5 py-0.5 rounded-full bg-white/[0.06] border border-white/[0.08] text-[11px] text-white/70"
                    >
                      {g}
                    </span>
                  ))}
                </div>
              )}

              <div className="flex flex-wrap items-center gap-3 pt-2">
                <Button
                  variant="accent"
                  accentBg={accent}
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
                  onClick={() => toggleWatchlist.mutate()}
                >
                  {inWatchlist ? (
                    <BookmarkFill
                      className="w-4 h-4"
                      style={{ color: accent }}
                    />
                  ) : (
                    <Bookmark className="w-4 h-4" />
                  )}
                  {inWatchlist ? "In Watchlist" : "Watchlist"}
                </Button>

                <Button
                  variant="glass"
                  onClick={() => markPlayed.mutate(!progress?.completed)}
                >
                  <Check className="w-4 h-4" />
                  {progress?.completed ? "Watched" : "Mark Watched"}
                </Button>

                {user?.role === "admin" && (
                  <>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => refreshMetadata.mutate()}
                      title="Refresh metadata"
                    >
                      <ArrowsRotateRight className="w-3.5 h-3.5" /> Refresh
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        setEditTitle(item.title);
                        setEditOverview(item.overview ?? "");
                        setEditOpen(true);
                      }}
                    >
                      <Pencil className="w-3.5 h-3.5" /> Edit
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        setIdTmdb(item.externalIds?.tmdb ?? "");
                        setIdImdb(item.externalIds?.imdb ?? "");
                        setIdQuery(item.title);
                        setIdYear(
                          item.releaseYear ? String(item.releaseYear) : "",
                        );
                        setIdentifyOpen(true);
                      }}
                    >
                      <Magnifier className="w-3.5 h-3.5" /> Identify
                    </Button>
                    <Button
                      variant="danger"
                      size="sm"
                      onClick={() => setDeleteOpen(true)}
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
            <span className="font-mono text-[11px] text-white/45">
              {streams.length} sources
            </span>
          </div>
          {streams.length === 0 ? (
            <div className="p-6 rounded-2xl bg-[#09090B] border border-white/[0.08] text-xs text-white/45">
              No local files or add-on streams resolved for this title.
            </div>
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              {streams.map((st) => (
                <button
                  key={st.id}
                  type="button"
                  onClick={() =>
                    void launchMedia(item, { preferredStream: st })
                  }
                  className="p-4 rounded-2xl bg-[#09090B] border border-white/[0.08] hover:border-white/[0.25] text-left flex items-center justify-between gap-4 transition-all cursor-pointer"
                >
                  <div className="flex items-center gap-3 min-w-0">
                    <div
                      className={`w-9 h-9 rounded-xl flex items-center justify-center shrink-0 ${
                        st.origin === "local"
                          ? "bg-emerald-500/15 text-emerald-400"
                          : "bg-sky-500/15 text-sky-400"
                      }`}
                    >
                      {st.origin === "local" ? (
                        <HardDrive className="w-4 h-4" />
                      ) : (
                        <Cloud className="w-4 h-4" />
                      )}
                    </div>
                    <div className="min-w-0">
                      <div className="text-xs font-semibold truncate">
                        {st.title}
                      </div>
                      <div className="font-mono text-[10px] text-white/50 truncate">
                        {st.providerName} · {st.resolution || "Auto"} ·{" "}
                        {st.videoCodec || st.container || "Stream"} ·{" "}
                        {st.playbackMode} · {formatBytes(st.fileSize)}
                      </div>
                    </div>
                  </div>
                  <span className="px-2.5 py-1 rounded-full bg-white/10 font-mono text-[10px] shrink-0">
                    Play
                  </span>
                </button>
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
                <button
                  key={`${c.person.id}-${c.order}`}
                  type="button"
                  onClick={() => setSelectedPersonId(c.person.id)}
                  className="p-3 rounded-2xl bg-[#09090B] border border-white/[0.08] hover:border-white/30 text-left space-y-1.5 transition-colors cursor-pointer"
                >
                  <div className="text-xs font-semibold truncate">
                    {c.person.name}
                  </div>
                  <div className="text-[11px] text-white/45 truncate">
                    {c.characterName || c.role}
                  </div>
                </button>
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
                <PosterCard
                  key={sim.id}
                  item={sim}
                  onOpen={(m) =>
                    void navigate({
                      to:
                        m.kind === "series"
                          ? "/series/$mediaId"
                          : "/movie/$mediaId",
                      params: { mediaId: m.id },
                    })
                  }
                />
              ))}
            </div>
          </section>
        )}
      </div>

      <AmoledDialog
        open={editOpen}
        onOpenChange={setEditOpen}
        title="Edit Metadata"
        description="Updates are saved and locked against automatic scanner overwrites."
      >
        <div className="space-y-3">
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="edit-title">
              Title
            </label>
            <Input
              id="edit-title"
              value={editTitle}
              onChange={(e) => setEditTitle(e.target.value)}
            />
          </div>
          <div className="space-y-1">
            <label
              className="text-[11px] text-white/60"
              htmlFor="edit-overview"
            >
              Overview
            </label>
            <textarea
              id="edit-overview"
              rows={4}
              value={editOverview}
              onChange={(e) => setEditOverview(e.target.value)}
              className="w-full bg-black border border-white/[0.14] focus:border-white/40 rounded-xl px-3.5 py-2 text-xs text-white focus:outline-none"
            />
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setEditOpen(false)}
            >
              Cancel
            </Button>
            <Button
              variant="accent"
              accentBg={accent}
              size="sm"
              disabled={saveEdit.isPending}
              onClick={() => saveEdit.mutate()}
            >
              Save Changes
            </Button>
          </div>
        </div>
      </AmoledDialog>

      <AmoledDialog
        open={selectedPersonId !== null}
        onOpenChange={(open) => {
          if (!open) setSelectedPersonId(null);
        }}
        title={personDetail?.person.name ?? "Cast & Crew"}
        description={personDetail?.person.bio ?? "Filmography in your library"}
      >
        {personLoading ? (
          <div className="py-6 text-xs text-white/45 font-mono">
            Loading filmography…
          </div>
        ) : personDetail && personDetail.credits.length > 0 ? (
          <div className="grid grid-cols-2 sm:grid-cols-3 gap-3 max-h-80 overflow-y-auto pt-1">
            {personDetail.credits.map((creditItem) => (
              <PosterCard
                key={creditItem.id}
                item={creditItem}
                onOpen={(m) => {
                  setSelectedPersonId(null);
                  void navigate({
                    to:
                      m.kind === "series"
                        ? "/series/$mediaId"
                        : "/movie/$mediaId",
                    params: { mediaId: m.id },
                  });
                }}
              />
            ))}
          </div>
        ) : (
          <div className="py-4 text-xs text-white/45">
            No other titles found in your library for this person.
          </div>
        )}
      </AmoledDialog>

      <AmoledDialog
        open={identifyOpen}
        onOpenChange={setIdentifyOpen}
        title="Identify Media"
        description="Match this item against external metadata providers by ID or title."
      >
        <div className="space-y-3">
          <div className="grid grid-cols-2 gap-2.5">
            <div className="space-y-1">
              <label className="text-[11px] text-white/60" htmlFor="id-tmdb">
                TMDB ID
              </label>
              <Input
                id="id-tmdb"
                placeholder="e.g. 603"
                value={idTmdb}
                onChange={(e) => setIdTmdb(e.target.value)}
              />
            </div>
            <div className="space-y-1">
              <label className="text-[11px] text-white/60" htmlFor="id-imdb">
                IMDb ID
              </label>
              <Input
                id="id-imdb"
                placeholder="e.g. tt0133093"
                value={idImdb}
                onChange={(e) => setIdImdb(e.target.value)}
              />
            </div>
          </div>
          <div className="grid grid-cols-3 gap-2.5">
            <div className="col-span-2 space-y-1">
              <label className="text-[11px] text-white/60" htmlFor="id-query">
                Title Query
              </label>
              <Input
                id="id-query"
                value={idQuery}
                onChange={(e) => setIdQuery(e.target.value)}
              />
            </div>
            <div className="space-y-1">
              <label className="text-[11px] text-white/60" htmlFor="id-year">
                Year
              </label>
              <Input
                id="id-year"
                placeholder="1999"
                value={idYear}
                onChange={(e) => setIdYear(e.target.value)}
              />
            </div>
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setIdentifyOpen(false)}
            >
              Cancel
            </Button>
            <Button
              variant="accent"
              accentBg={accent}
              size="sm"
              disabled={identifyMedia.isPending}
              onClick={() => identifyMedia.mutate()}
            >
              Identify
            </Button>
          </div>
        </div>
      </AmoledDialog>

      <AmoledDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title="Delete Media Item"
        description={`Remove "${item.title}" from the AETHER catalog? Underlying files on disk are not erased.`}
      >
        <div className="flex justify-end gap-2 pt-2">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setDeleteOpen(false)}
          >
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
      </AmoledDialog>
    </div>
  );
}
