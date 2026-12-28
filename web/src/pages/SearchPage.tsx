import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Magnifier } from "@gravity-ui/icons";
import { api } from "@/api/client";
import { cn } from "@/lib/cn";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { CatalogPosterCard } from "@/components/media/CatalogPosterCard";
import { PosterCard } from "@/components/media/PosterCard";
import {
  EmptyState,
  Input,
  PageHeader,
  PosterGridSkeleton,
  Select,
} from "@/components/ui/primitives";

type KindFilter = "" | "movie" | "series";

const KIND_OPTIONS = [
  { value: "", label: "All Types" },
  { value: "movie", label: "Movies" },
  { value: "series", label: "Series" },
] as const;

const RATING_OPTIONS = [
  { value: "0", label: "Any Rating" },
  { value: "7", label: "★ 7.0+" },
  { value: "8", label: "★ 8.0+" },
  { value: "8.5", label: "★ 8.5+" },
] as const;

export function SearchPage() {
  const openMedia = useOpenMedia();
  const { launchMedia } = usePlaybackLauncher();
  const { openCatalogItem, materializingId } = useMaterializeCatalog();

  const [query, setQuery] = useState("");
  const debouncedQuery = useDebouncedValue(query.trim(), 180);
  const [kind, setKind] = useState<KindFilter>("");
  const [minRatingStr, setMinRatingStr] = useState("0");
  const minRating = Number(minRatingStr);

  const { data, isFetching, isLoading, isPlaceholderData } = useQuery({
    queryKey: ["search", debouncedQuery, kind],
    queryFn: async () => {
      if (!debouncedQuery) {
        const { data: recent } = await api.GET("/media", {
          params: {
            query: { kind: kind || undefined, sort: "newest", limit: 24 },
          },
        });
        return {
          items: recent?.items ?? [],
          total: recent?.total ?? 0,
          resultKey: `:${kind}`,
        };
      }
      const { data: res } = await api.GET("/search", {
        params: {
          query: { q: debouncedQuery, kind: kind || undefined, limit: 48 },
        },
      });
      return {
        items: res?.items ?? [],
        total: res?.total ?? 0,
        resultKey: `${debouncedQuery}:${kind}`,
      };
    },
    placeholderData: (prev) => prev,
  });

  const { data: remoteData, isFetching: remoteFetching } = useQuery({
    queryKey: ["catalog-search", debouncedQuery, kind],
    queryFn: async () => {
      const { data: res } = await api.GET("/catalog/browse", {
        params: {
          query: {
            search: debouncedQuery,
            kind: kind || undefined,
          },
        },
      });
      return {
        items: res?.items ?? [],
        resultKey: `remote:${debouncedQuery}:${kind}`,
      };
    },
    enabled: debouncedQuery.length >= 2,
    placeholderData: (prev) => prev,
  });

  const filtered = useMemo(
    () =>
      (data?.items ?? []).filter(
        (item) =>
          minRating === 0 ||
          (typeof item.rating === "number" && item.rating >= minRating),
      ),
    [data?.items, minRating],
  );

  const remoteFiltered = useMemo(() => {
    if (debouncedQuery.length < 2) return [];
    const localIds = new Set(filtered.map((item) => item.id));
    return (remoteData?.items ?? []).filter((ci) => {
      if (ci.localMediaId && localIds.has(ci.localMediaId)) return false;
      return (
        minRating === 0 ||
        (typeof ci.rating === "number" && ci.rating >= minRating)
      );
    });
  }, [debouncedQuery, filtered, remoteData?.items, minRating]);

  const updating = (isFetching || remoteFetching) && !isLoading;

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        icon={Magnifier}
        title="Search"
        subtitle="Full-text search across local libraries and connected catalog add-ons"
      />

      <div className="flex flex-wrap items-center gap-3">
        <div className="relative flex-1 min-w-[220px]">
          <Input
            data-testid="search-page-input"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search titles, directors, genres..."
            className="pr-20"
          />
          <span
            aria-live="polite"
            className={cn(
              "pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 font-mono text-[10px] text-ink-subtle transition-opacity duration-150 ease-[var(--ease-silky)]",
              updating ? "opacity-100" : "opacity-0",
            )}
          >
            Updating…
          </span>
        </div>
        <Select
          ariaLabel="Filter media type"
          value={kind}
          onValueChange={setKind}
          options={KIND_OPTIONS}
          className="w-[136px]"
        />
        <Select
          ariaLabel="Minimum rating"
          value={minRatingStr}
          onValueChange={setMinRatingStr}
          options={RATING_OPTIONS}
          className="w-[136px]"
        />
      </div>

      {isLoading ? (
        <PosterGridSkeleton count={12} />
      ) : filtered.length === 0 && remoteFiltered.length === 0 ? (
        <EmptyState message="No matching titles found." />
      ) : (
        <div className="space-y-8">
          {filtered.length > 0 && (
            <div
              key={data?.resultKey}
              className={cn(
                "grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4 transition-opacity duration-150 ease-[var(--ease-silky)]",
                isPlaceholderData ? "opacity-60" : "opacity-100",
              )}
            >
              {filtered.map((item) => (
                <PosterCard
                  key={item.id}
                  item={item}
                  onOpen={openMedia}
                  onPlay={(m) => void launchMedia(m)}
                />
              ))}
            </div>
          )}

          {remoteFiltered.length > 0 && (
            <section className="space-y-4">
              {filtered.length > 0 && (
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-semibold">
                    From Add-on Catalogs
                  </h2>
                  <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                    {remoteFiltered.length} titles
                  </span>
                </div>
              )}
              <div
                key={remoteData?.resultKey}
                className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4"
              >
                {remoteFiltered.map((item) => (
                  <CatalogPosterCard
                    key={item.id}
                    item={item}
                    busy={materializingId === item.id}
                    onOpen={(ci) => void openCatalogItem(ci)}
                  />
                ))}
              </div>
            </section>
          )}
        </div>
      )}
    </div>
  );
}
