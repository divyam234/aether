import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowUpRightFromSquare,
  ThumbsDown,
  ThumbsDownFill,
  ThumbsUp,
  ThumbsUpFill,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import {
  api,
  extractErrorMessage,
  type MediaFeedbackKind,
  type MediaItem,
} from "@/api/client";
import type { components } from "@/api/schema";

type MediaCredit = components["schemas"]["MediaCredit"];
type MediaVideo = components["schemas"]["MediaVideo"];
import { cn } from "@/lib/cn";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { CatalogPosterCard } from "@/components/media/CatalogPosterCard";
import {
  Badge,
  BaseButton,
  Button,
  Dialog,
  FilterPill,
  FormField,
  Input,
  Textarea,
} from "@/components/ui/primitives";

export function formatVoteCount(count?: number): string {
  if (!count || count <= 0) return "";
  if (count >= 1000) return `${(count / 1000).toFixed(1).replace(/\.0$/, "")}k`;
  return String(count);
}

const langDisplayNames = (() => {
  try {
    return new Intl.DisplayNames(["en"], {
      type: "language",
      fallback: "none",
    });
  } catch {
    return null;
  }
})();

export function formatLanguageName(code?: string): string | undefined {
  const clean = code?.trim().toLowerCase();
  if (!clean || clean === "und") return undefined;
  try {
    return langDisplayNames?.of(clean) ?? clean.toUpperCase();
  } catch {
    return clean.toUpperCase();
  }
}

export function StatusBadge({ status }: { status?: string }) {
  const clean = status?.trim();
  if (!clean) return null;
  const lower = clean.toLowerCase();
  const tone =
    lower === "returning series" || lower === "in production"
      ? ("info" as const)
      : lower === "planned" || lower === "post production"
        ? ("warning" as const)
        : lower === "canceled" || lower === "cancelled"
          ? ("danger" as const)
          : ("neutral" as const);
  return (
    <Badge tone={tone} shape="tag" mono>
      {clean}
    </Badge>
  );
}

export function HeroTitleLogo({
  title,
  logoUrl,
}: {
  title: string;
  logoUrl?: string;
}) {
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const showLogo = Boolean(logoUrl) && failedSrc !== logoUrl;

  if (showLogo && logoUrl) {
    return (
      <div className="py-1">
        <h1 className="sr-only">{title}</h1>
        <img
          src={logoUrl}
          alt={title}
          onError={() => setFailedSrc(logoUrl)}
          className="max-h-20 sm:max-h-28 max-w-[min(100%,420px)] w-auto object-contain object-left select-none"
        />
      </div>
    );
  }
  return (
    <h1 className="text-3xl sm:text-5xl font-bold tracking-tight">{title}</h1>
  );
}

export function TrailerDialog({
  title,
  videos,
  onClose,
}: {
  title: string;
  videos: MediaVideo[];
  onClose: () => void;
}) {
  const [activeKey, setActiveKey] = useState(() => videos[0]?.key ?? "");
  const active = videos.find((v) => v.key === activeKey) ?? videos[0];

  if (!active) return null;

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={`${title} · ${active.type || "Trailer"}`}
      description={active.name}
      maxWidth="max-w-4xl"
    >
      <div className="space-y-3">
        <div className="aspect-video w-full rounded-2xl overflow-hidden bg-canvas border border-line">
          <iframe
            key={active.key}
            title={active.name}
            src={`https://www.youtube-nocookie.com/embed/${encodeURIComponent(active.key)}?autoplay=1&rel=0`}
            allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
            allowFullScreen
            className="w-full h-full border-0"
          />
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2">
          {videos.length > 1 ? (
            <div className="flex items-center gap-1.5 overflow-x-auto no-scrollbar max-w-full">
              {videos.map((v) => (
                <FilterPill
                  key={v.key}
                  active={v.key === active.key}
                  onClick={() => setActiveKey(v.key)}
                  className="px-3 shrink-0"
                >
                  {v.name}
                  <span className="font-mono text-[10px] opacity-60 ml-1.5">
                    {v.type}
                  </span>
                </FilterPill>
              ))}
            </div>
          ) : (
            <span className="font-mono text-[10px] text-ink-subtle">
              {active.official ? "Official YouTube video" : "YouTube video"}
            </span>
          )}
          <Button
            variant="ghost"
            size="xs"
            onClick={() =>
              window.open(
                `https://www.youtube.com/watch?v=${encodeURIComponent(active.key)}`,
                "_blank",
                "noopener,noreferrer",
              )
            }
          >
            <ArrowUpRightFromSquare className="w-3.5 h-3.5" /> Open on YouTube
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

function nameInitials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0]}${parts[parts.length - 1][0]}`.toUpperCase();
}

export function CastPortrait({
  src,
  name,
  className,
  textClassName = "text-sm",
}: {
  src?: string;
  name: string;
  className?: string;
  textClassName?: string;
}) {
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const showImage = Boolean(src) && failedSrc !== src;

  if (showImage && src) {
    return (
      <img
        src={src}
        alt={name}
        loading="lazy"
        decoding="async"
        onError={() => setFailedSrc(src)}
        className={cn("w-full h-full object-cover object-top", className)}
      />
    );
  }
  return (
    <div
      aria-hidden="true"
      className={cn(
        "w-full h-full bg-surface-elevated text-ink-muted flex items-center justify-center font-semibold select-none",
        textClassName,
      )}
    >
      {nameInitials(name)}
    </div>
  );
}

export function CastCrewGrid({
  credits,
  onSelectPerson,
}: {
  credits: MediaCredit[];
  onSelectPerson: (personId: string) => void;
}) {
  return (
    <div className="flex flex-wrap items-start gap-2 sm:gap-3">
      {credits.slice(0, 12).map((c) => (
        <BaseButton
          key={`${c.person.id}-${c.order}`}
          type="button"
          onClick={() => onSelectPerson(c.person.id)}
          className="group w-24 sm:w-28 flex flex-col items-center text-center gap-1.5 p-2 rounded-2xl hover:bg-surface-hover transition-[background-color,transform] duration-150 ease-[var(--ease-silky)] aether-press-subtle cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus"
        >
          <div className="w-16 h-16 sm:w-[72px] sm:h-[72px] rounded-full overflow-hidden bg-surface-elevated border border-line-subtle shrink-0">
            <CastPortrait
              src={c.person.profileUrl}
              name={c.person.name}
              className="aether-media-zoom"
              textClassName="text-sm"
            />
          </div>
          <div className="w-full min-w-0 space-y-0.5">
            <div className="text-xs font-semibold truncate w-full text-ink">
              {c.person.name}
            </div>
            <div className="text-[11px] text-ink-subtle truncate w-full capitalize">
              {c.characterName || c.role}
            </div>
          </div>
        </BaseButton>
      ))}
    </div>
  );
}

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
  personName: initialName,
  profileUrl: initialProfileUrl,
  onClose,
}: {
  personId: string;
  personName?: string;
  profileUrl?: string;
  onClose: () => void;
}) {
  const { openCatalogItem, materializingId } = useMaterializeCatalog();
  const { data: personDetail, isLoading } = useQuery({
    queryKey: ["person", personId],
    queryFn: async () => {
      const { data, error } = await api.GET("/people/{personId}", {
        params: { path: { personId } },
      });
      if (error) return null;
      return data ?? null;
    },
    enabled: !initialName,
    retry: false,
  });

  const personName = initialName || personDetail?.person.name || "";
  const profileUrl = initialProfileUrl || personDetail?.person.profileUrl;
  const { data: catalogCredits = [], isLoading: loadingCatalog } = useQuery({
    queryKey: ["person-catalog", personName],
    queryFn: async () => {
      const { data } = await api.GET("/catalog/browse", {
        params: { query: { search: personName } },
      });
      return data?.items ?? [];
    },
    enabled: personName.length >= 2,
    staleTime: 60_000,
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={personName || "Cast & Crew"}
      description={
        profileUrl ? undefined : (personDetail?.person.bio ?? "Filmography")
      }
    >
      {profileUrl && (
        <div className="flex items-center gap-3 pb-1">
          <div className="w-12 h-12 rounded-full overflow-hidden border border-line-subtle shrink-0">
            <CastPortrait
              src={profileUrl}
              name={personName}
              textClassName="text-xs"
            />
          </div>
          <p className="text-xs text-ink-muted line-clamp-2">
            {personDetail?.person.bio ?? "Filmography"}
          </p>
        </div>
      )}
      {isLoading || loadingCatalog ? (
        <div className="min-h-[260px] grid grid-cols-2 sm:grid-cols-3 gap-3 pt-1">
          {(["p-sk-1", "p-sk-2", "p-sk-3"] as const).map((key) => (
            <div key={key} className="space-y-2">
              <div className="aspect-[2/3] rounded-2xl aether-skeleton" />
              <div className="h-4 w-3/4 rounded aether-skeleton" />
            </div>
          ))}
        </div>
      ) : catalogCredits.length > 0 ? (
        <div className="min-h-[260px] grid grid-cols-2 sm:grid-cols-3 gap-3 max-h-80 overflow-y-auto pt-1">
          {catalogCredits.map((creditItem) => (
            <CatalogPosterCard
              key={creditItem.id}
              item={creditItem}
              busy={materializingId === creditItem.id}
              onOpen={(ci) => {
                onClose();
                void openCatalogItem(ci);
              }}
            />
          ))}
        </div>
      ) : (
        <div className="min-h-[260px] py-4 text-xs text-ink-subtle">
          No titles found for this person.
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
