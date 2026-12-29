import { useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import {
  ArrowUpRightFromSquare,
  ArrowsRotateRight,
  Cloud,
  HardDrive,
  PlayFill,
  Thunderbolt,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import {
  api,
  extractErrorMessage,
  type Episode,
  type MediaItem,
  type StreamSource,
} from "@/api/client";

type StreamOrigin = StreamSource["origin"];
import { cn } from "@/lib/cn";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { openPlayer } from "@/state/store";
import { formatBytes } from "@/components/media/MediaDetailShared";
import {
  Badge,
  BaseButton,
  Button,
  Dialog,
  EmptyState,
  FilterPill,
  Input,
  Select,
} from "@/components/ui/primitives";

type ResolutionBucket = "all" | "4K" | "1080p" | "720p" | "SD";
type OriginFilter = "all" | StreamOrigin;
type SortOption = "best" | "resolution" | "size_desc" | "size_asc";

const EMPTY_STREAMS: StreamSource[] = [];
const RESOLUTION_ORDER: readonly Exclude<ResolutionBucket, "all">[] = [
  "4K",
  "1080p",
  "720p",
  "SD",
];
const ORIGIN_META: readonly { value: StreamOrigin; label: string }[] = [
  { value: "local", label: "Local" },
  { value: "debrid", label: "Debrid" },
  { value: "addon", label: "Add-on" },
];
const SORT_OPTIONS: readonly { value: SortOption; label: string }[] = [
  { value: "best", label: "Best Match" },
  { value: "resolution", label: "Resolution ↓" },
  { value: "size_desc", label: "Size ↓" },
  { value: "size_asc", label: "Size ↑" },
];

const RE_SIZE = /(\d+(?:\.\d+)?)\s*(TiB|TB|GiB|GB|MiB|MB)\b/i;

function classifyResolution(
  st: StreamSource,
): Exclude<ResolutionBucket, "all"> | null {
  const haystack = `${st.resolution ?? ""} ${st.title}`;
  if (/\b(2160p|4k|uhd)\b/i.test(haystack)) return "4K";
  if (/\b1080p\b/i.test(haystack)) return "1080p";
  if (/\b720p\b/i.test(haystack)) return "720p";
  if (/\b(480p|576p|sd)\b/i.test(haystack)) return "SD";
  return null;
}

function resolutionRank(res: Exclude<ResolutionBucket, "all"> | null): number {
  switch (res) {
    case "4K":
      return 4;
    case "1080p":
      return 3;
    case "720p":
      return 2;
    case "SD":
      return 1;
    default:
      return 0;
  }
}

function effectiveFileSize(st: StreamSource): number {
  if (st.fileSize && st.fileSize > 0) return st.fileSize;
  const match = RE_SIZE.exec(st.title);
  if (!match) return 0;
  const value = Number.parseFloat(match[1]);
  if (!Number.isFinite(value) || value <= 0) return 0;
  const unit = match[2].toLowerCase();
  if (unit === "tb" || unit === "tib") return value * 1024 * 1024 * 1024 * 1024;
  if (unit === "gb" || unit === "gib") return value * 1024 * 1024 * 1024;
  return value * 1024 * 1024;
}

function splitStreamTitle(title: string): { primary: string; extra: string } {
  const lines = title
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
  if (lines.length <= 1) {
    return { primary: lines[0] ?? title, extra: "" };
  }
  return { primary: lines[0], extra: lines.slice(1).join(" · ") };
}

interface IndexedStream {
  stream: StreamSource;
  resBucket: Exclude<ResolutionBucket, "all"> | null;
  sizeBytes: number;
  primary: string;
  extra: string;
  searchText: string;
}

function VirtualizedStreamList({
  items,
  onSelect,
}: {
  items: IndexedStream[];
  onSelect: (stream: StreamSource) => void;
}) {
  "use no memo";
  const scrollRef = useRef<HTMLDivElement>(null);
  const virtualizer = useVirtualizer({
    count: items.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => 76,
    overscan: 8,
  });

  return (
    <div
      ref={scrollRef}
      data-testid="stream-picker-list"
      className="h-[min(56vh,460px)] overflow-y-auto pr-1"
    >
      <div
        className="relative w-full"
        style={{ height: `${virtualizer.getTotalSize()}px` }}
      >
        {virtualizer.getVirtualItems().map((row) => {
          const entry = items[row.index];
          if (!entry) return null;
          const st = entry.stream;
          const sizeLabel =
            entry.sizeBytes > 0 ? formatBytes(entry.sizeBytes) : "";

          return (
            <div
              key={st.id}
              style={{
                position: "absolute",
                top: 0,
                left: 0,
                width: "100%",
                transform: `translateY(${row.start}px)`,
              }}
              className="pb-1.5"
            >
              <BaseButton
                type="button"
                onClick={() => onSelect(st)}
                className="w-full h-[70px] px-3.5 rounded-2xl bg-surface-elevated/60 hover:bg-surface-hover border border-line hover:border-line-hover transition-[background-color,border-color,transform] duration-150 ease-[var(--ease-silky)] aether-press-subtle flex items-center justify-between gap-3 text-left cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus"
              >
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

                <div className="flex-1 min-w-0 space-y-1">
                  <div className="text-xs font-semibold truncate text-ink">
                    {entry.primary}
                  </div>
                  <div className="flex items-center gap-1.5 min-w-0 overflow-hidden">
                    {st.origin === "local" && (
                      <Badge tone="success" shape="tag" mono>
                        Local
                      </Badge>
                    )}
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
                    {entry.resBucket && (
                      <Badge
                        tone={entry.resBucket === "4K" ? "info" : "neutral"}
                        shape="tag"
                        mono
                      >
                        {entry.resBucket}
                      </Badge>
                    )}
                    {st.hdrFormat && (
                      <Badge tone="warning" shape="tag" mono>
                        {st.hdrFormat}
                      </Badge>
                    )}
                    <span className="font-mono tabular-nums text-[10px] text-ink-subtle truncate">
                      {[
                        st.providerName,
                        sizeLabel,
                        st.videoCodec ? st.videoCodec.toUpperCase() : "",
                        entry.extra,
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </div>
                </div>

                <Badge tone="glass" shape="pill" mono className="shrink-0">
                  {st.playbackMode === "external" ? "Open" : "Play"}
                </Badge>
              </BaseButton>
            </div>
          );
        })}
      </div>
    </div>
  );
}

export function StreamPickerDialog({
  item,
  episode,
  startPositionSeconds,
  onClose,
}: {
  item: MediaItem;
  episode?: Episode;
  startPositionSeconds?: number;
  onClose: () => void;
}) {
  const [search, setSearch] = useState("");
  const [resolution, setResolution] = useState<ResolutionBucket>("all");
  const [cachedOnly, setCachedOnly] = useState(false);
  const [hdrOnly, setHdrOnly] = useState(false);
  const [origin, setOrigin] = useState<OriginFilter>("all");
  const [provider, setProvider] = useState<string>("all");
  const [sortBy, setSortBy] = useState<SortOption>("best");

  const debouncedSearch = useDebouncedValue(search.trim().toLowerCase(), 120);

  const {
    data: streamsData,
    isLoading,
    isFetching,
    isError,
    error,
    refetch,
  } = useQuery({
    queryKey: ["media", item.id, "streams", episode?.id ?? "movie"],
    staleTime: 60_000,
    queryFn: async () => {
      const targetMediaId = item.externalIds?.tmdb
        ? `tmdb:${item.kind}:${item.externalIds.tmdb}`
        : item.id;
      const { data, error: reqError } = await api.GET(
        "/media/{mediaId}/streams",
        {
          params: {
            path: { mediaId: targetMediaId },
            query: episode ? { episodeId: episode.id } : undefined,
          },
        },
      );
      if (reqError) {
        throw new Error(
          extractErrorMessage(reqError, "Failed to resolve streams"),
        );
      }
      return data?.streams ?? EMPTY_STREAMS;
    },
  });

  const streams = streamsData ?? EMPTY_STREAMS;

  const indexed = useMemo<IndexedStream[]>(() => {
    return streams.map((stream) => {
      const { primary, extra } = splitStreamTitle(stream.title);
      return {
        stream,
        resBucket: classifyResolution(stream),
        sizeBytes: effectiveFileSize(stream),
        primary,
        extra,
        searchText: [
          stream.title,
          stream.providerName,
          stream.resolution,
          stream.hdrFormat,
          stream.videoCodec,
          stream.audioCodec,
          stream.container,
          stream.edition,
        ]
          .filter(Boolean)
          .join(" ")
          .toLowerCase(),
      };
    });
  }, [streams]);

  const facets = useMemo(() => {
    const resCounts = new Map<Exclude<ResolutionBucket, "all">, number>();
    const originCounts = new Map<StreamOrigin, number>();
    const providerSet = new Set<string>();
    let cachedCount = 0;
    let hdrCount = 0;

    for (const entry of indexed) {
      if (entry.resBucket) {
        resCounts.set(
          entry.resBucket,
          (resCounts.get(entry.resBucket) ?? 0) + 1,
        );
      }
      originCounts.set(
        entry.stream.origin,
        (originCounts.get(entry.stream.origin) ?? 0) + 1,
      );
      if (entry.stream.providerName) {
        providerSet.add(entry.stream.providerName);
      }
      if (entry.stream.origin === "local" || entry.stream.cached === true) {
        cachedCount++;
      }
      if (entry.stream.hdrFormat) {
        hdrCount++;
      }
    }

    return {
      resCounts,
      originCounts,
      providers: [...providerSet].sort((a, b) => a.localeCompare(b)),
      cachedCount,
      hdrCount,
    };
  }, [indexed]);

  const providerOptions = useMemo(
    () => [
      { value: "all", label: "All Providers" },
      ...facets.providers.map((name) => ({ value: name, label: name })),
    ],
    [facets.providers],
  );

  const filteredStreams = useMemo(() => {
    const tokens = debouncedSearch
      ? debouncedSearch.split(/\s+/).filter(Boolean)
      : [];
    const matched = indexed.filter((entry) => {
      if (resolution !== "all" && entry.resBucket !== resolution) return false;
      if (
        cachedOnly &&
        entry.stream.origin !== "local" &&
        entry.stream.cached !== true
      ) {
        return false;
      }
      if (hdrOnly && !entry.stream.hdrFormat) return false;
      if (origin !== "all" && entry.stream.origin !== origin) return false;
      if (provider !== "all" && entry.stream.providerName !== provider) {
        return false;
      }
      if (tokens.length > 0) {
        for (const token of tokens) {
          if (!entry.searchText.includes(token)) return false;
        }
      }
      return true;
    });

    if (sortBy === "best") return matched;
    const sorted = [...matched];
    if (sortBy === "resolution") {
      sorted.sort(
        (a, b) =>
          resolutionRank(b.resBucket) - resolutionRank(a.resBucket) ||
          b.stream.score - a.stream.score,
      );
    } else if (sortBy === "size_desc") {
      sorted.sort(
        (a, b) => b.sizeBytes - a.sizeBytes || b.stream.score - a.stream.score,
      );
    } else if (sortBy === "size_asc") {
      sorted.sort((a, b) => {
        if (a.sizeBytes === 0 && b.sizeBytes === 0) {
          return b.stream.score - a.stream.score;
        }
        if (a.sizeBytes === 0) return 1;
        if (b.sizeBytes === 0) return -1;
        return a.sizeBytes - b.sizeBytes || b.stream.score - a.stream.score;
      });
    }
    return sorted;
  }, [
    indexed,
    debouncedSearch,
    resolution,
    cachedOnly,
    hdrOnly,
    origin,
    provider,
    sortBy,
  ]);

  const hasActiveFilters =
    search.trim() !== "" ||
    resolution !== "all" ||
    cachedOnly ||
    hdrOnly ||
    origin !== "all" ||
    provider !== "all";

  const resetFilters = () => {
    setSearch("");
    setResolution("all");
    setCachedOnly(false);
    setHdrOnly(false);
    setOrigin("all");
    setProvider("all");
  };

  const handleSelectStream = (stream: StreamSource) => {
    if (stream.playbackMode === "external") {
      window.open(stream.url, "_blank", "noopener,noreferrer");
      toast(`Opened external stream from ${stream.providerName}`);
      onClose();
      return;
    }
    openPlayer({
      media: item,
      episode,
      stream,
      allStreams: streams.length > 0 ? streams : [stream],
      startPositionSeconds,
    });
    onClose();
  };

  const title = episode
    ? `S${String(episode.seasonNumber).padStart(2, "0")}E${String(episode.episodeNumber).padStart(2, "0")} · ${episode.title}`
    : item.title;

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={title}
      description="Choose a stream to Direct Play"
      maxWidth="max-w-3xl"
    >
      <div className="space-y-3">
        {/* Controls stack */}
        <div className="space-y-2.5">
          <div className="flex flex-col sm:flex-row gap-2">
            <Input
              data-testid="stream-picker-search"
              size="sm"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Filter by release, codec, language, group…"
              className="flex-1"
            />
            <div className="flex items-center gap-2 shrink-0">
              {facets.providers.length > 1 && (
                <Select
                  ariaLabel="Filter by provider"
                  value={provider}
                  onValueChange={setProvider}
                  options={providerOptions}
                />
              )}
              <Select
                ariaLabel="Sort streams"
                value={sortBy}
                onValueChange={setSortBy}
                options={SORT_OPTIONS}
              />
            </div>
          </div>

          <div className="flex items-center gap-1.5 overflow-x-auto no-scrollbar">
            <FilterPill
              active={resolution === "all"}
              onClick={() => setResolution("all")}
              className="px-3"
            >
              All
            </FilterPill>
            {RESOLUTION_ORDER.map((bucket) => {
              const count = facets.resCounts.get(bucket) ?? 0;
              if (count === 0) return null;
              return (
                <FilterPill
                  key={bucket}
                  active={resolution === bucket}
                  onClick={() =>
                    setResolution((prev) => (prev === bucket ? "all" : bucket))
                  }
                  className="px-3"
                >
                  {bucket}
                  <span className="font-mono tabular-nums text-[10px] opacity-60 ml-1">
                    {count}
                  </span>
                </FilterPill>
              );
            })}
            {facets.cachedCount > 0 && (
              <FilterPill
                active={cachedOnly}
                onClick={() => setCachedOnly((prev) => !prev)}
                className="px-3"
              >
                Cached
                <span className="font-mono tabular-nums text-[10px] opacity-60 ml-1">
                  {facets.cachedCount}
                </span>
              </FilterPill>
            )}
            {facets.hdrCount > 0 && (
              <FilterPill
                active={hdrOnly}
                onClick={() => setHdrOnly((prev) => !prev)}
                className="px-3"
              >
                HDR / DV
                <span className="font-mono tabular-nums text-[10px] opacity-60 ml-1">
                  {facets.hdrCount}
                </span>
              </FilterPill>
            )}
            {facets.originCounts.size > 1 &&
              ORIGIN_META.map(({ value, label }) => {
                if (!facets.originCounts.has(value)) return null;
                return (
                  <FilterPill
                    key={value}
                    active={origin === value}
                    onClick={() =>
                      setOrigin((prev) => (prev === value ? "all" : value))
                    }
                    className="px-3"
                  >
                    {label}
                  </FilterPill>
                );
              })}
            {hasActiveFilters && (
              <Button
                variant="ghost"
                size="xs"
                onClick={resetFilters}
                className="shrink-0"
              >
                Reset
              </Button>
            )}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
              {isLoading
                ? "Resolving streams…"
                : `${filteredStreams.length.toLocaleString()} of ${streams.length.toLocaleString()} ${streams.length === 1 ? "stream" : "streams"}`}
            </span>
            <div className="flex items-center gap-2">
              <Button
                variant="ghost"
                size="xs"
                disabled={isFetching}
                onClick={() => void refetch()}
              >
                <ArrowsRotateRight className="w-3.5 h-3.5" /> Refresh
              </Button>
              <Button
                variant="accent"
                size="xs"
                data-testid="stream-picker-play-best"
                disabled={filteredStreams.length === 0}
                onClick={() => {
                  const first = filteredStreams[0];
                  if (first) handleSelectStream(first.stream);
                }}
              >
                <PlayFill className="w-3.5 h-3.5" /> Play Best
              </Button>
            </div>
          </div>
        </div>

        {/* Stream list / states */}
        {isLoading ? (
          <div className="h-[min(56vh,460px)] space-y-2 overflow-hidden">
            {(["s1", "s2", "s3", "s4", "s5"] as const).map((key) => (
              <div key={key} className="h-[70px] rounded-2xl aether-skeleton" />
            ))}
          </div>
        ) : isError ? (
          <EmptyState
            className="p-10"
            message={extractErrorMessage(error, "Failed to resolve streams")}
            action={
              <Button
                variant="surface"
                size="sm"
                onClick={() => void refetch()}
              >
                Retry
              </Button>
            }
          />
        ) : streams.length === 0 ? (
          <EmptyState
            className="p-10"
            message="No local files or add-on streams resolved for this title."
            action={
              <Button
                variant="surface"
                size="sm"
                onClick={() => void refetch()}
              >
                <ArrowsRotateRight className="w-3.5 h-3.5" /> Refresh
              </Button>
            }
          />
        ) : filteredStreams.length === 0 ? (
          <EmptyState
            className="p-10"
            message="No streams match your current filters."
            action={
              <Button variant="surface" size="sm" onClick={resetFilters}>
                Clear Filters
              </Button>
            }
          />
        ) : (
          <VirtualizedStreamList
            items={filteredStreams}
            onSelect={handleSelectStream}
          />
        )}
      </div>
    </Dialog>
  );
}
