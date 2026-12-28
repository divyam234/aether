import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowUpRightFromSquare,
  Cloud,
  HardDrive,
  ThumbsDown,
  ThumbsDownFill,
  ThumbsUp,
  ThumbsUpFill,
  Thunderbolt,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import {
  api,
  extractErrorMessage,
  type MediaFeedbackKind,
  type MediaItem,
  type StreamSource,
} from "@/api/client";
import { cn } from "@/lib/cn";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { PosterCard } from "@/components/media/PosterCard";
import {
  Badge,
  BaseButton,
  Button,
  Dialog,
  FormField,
  Input,
  Surface,
  Textarea,
} from "@/components/ui/primitives";

export function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return "—";
  const gb = bytes / (1024 * 1024 * 1024);
  if (gb >= 1) return `${gb.toFixed(1)} GB`;
  return `${Math.round(bytes / (1024 * 1024))} MB`;
}

export function formatRuntime(sec?: number): string {
  if (!sec || sec <= 0) return "";
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  return h > 0 ? `${h}h ${m}m` : `${m}m`;
}

export function MediaFeedbackButtons({ mediaId }: { mediaId: string }) {
  const queryClient = useQueryClient();

  const { data: feedback } = useQuery({
    queryKey: ["media", mediaId, "feedback"],
    queryFn: async () => {
      const { data } = await api.GET("/media/{mediaId}/feedback", {
        params: { path: { mediaId } },
      });
      return data?.feedback ?? null;
    },
  });

  const setFeedback = useMutation({
    mutationFn: async (next: MediaFeedbackKind) => {
      if (feedback === next) {
        const { error } = await api.DELETE("/media/{mediaId}/feedback", {
          params: { path: { mediaId } },
        });
        if (error) throw new Error(extractErrorMessage(error));
        return null;
      }
      const { data, error } = await api.PUT("/media/{mediaId}/feedback", {
        params: { path: { mediaId } },
        body: { feedback: next },
      });
      if (error) throw new Error(extractErrorMessage(error));
      return data?.feedback ?? next;
    },
    onSuccess: (next) => {
      void queryClient.invalidateQueries({
        queryKey: ["media", mediaId, "feedback"],
      });
      void queryClient.invalidateQueries({ queryKey: ["discover-explore"] });
      if (next === "liked") toast.success("Added to your taste profile");
      else if (next === "disliked") toast.success("We'll show less like this");
      else toast.success("Feedback cleared");
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <div className="inline-flex items-center gap-1.5">
      <Button
        variant={feedback === "liked" ? "accent" : "glass"}
        size="sm"
        aria-label="Like title"
        aria-pressed={feedback === "liked"}
        disabled={setFeedback.isPending}
        onClick={() => setFeedback.mutate("liked")}
      >
        {feedback === "liked" ? (
          <ThumbsUpFill className="w-4 h-4" />
        ) : (
          <ThumbsUp className="w-4 h-4" />
        )}
      </Button>
      <Button
        variant={feedback === "disliked" ? "danger" : "glass"}
        size="sm"
        aria-label="Dislike title"
        aria-pressed={feedback === "disliked"}
        disabled={setFeedback.isPending}
        onClick={() => setFeedback.mutate("disliked")}
      >
        {feedback === "disliked" ? (
          <ThumbsDownFill className="w-4 h-4" />
        ) : (
          <ThumbsDown className="w-4 h-4" />
        )}
      </Button>
    </div>
  );
}

export function EditMediaDialog({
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

export function IdentifyMediaDialog({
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

export function PersonFilmographyDialog({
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

export function DeleteMediaDialog({
  item,
  backTo,
  onClose,
}: {
  item: MediaItem;
  backTo: "/movies" | "/tv";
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
      void navigate({ to: backTo });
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

export function StreamSourceGrid({
  streams,
  onSelect,
  columns = 2,
}: {
  streams: StreamSource[];
  onSelect: (stream: StreamSource, forceRemux?: boolean) => void;
  columns?: 1 | 2;
}) {
  return (
    <div
      className={cn(
        "grid gap-3",
        columns === 2 ? "grid-cols-1 md:grid-cols-2" : "grid-cols-1",
      )}
    >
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
            onClick={() => onSelect(st)}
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
                {st.origin === "debrid" && st.cached === undefined && (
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
                {st.videoCodec || st.container || "Stream"} · {st.playbackMode}{" "}
                · {formatBytes(st.fileSize)}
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
                  onClick={() => onSelect(st, true)}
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
  );
}
