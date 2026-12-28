import { useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Calendar } from "@gravity-ui/icons";
import { api, type CalendarEntry } from "@/api/client";
import { cn } from "@/lib/cn";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { MediaArt } from "@/components/media/MediaArt";
import {
  Badge,
  BaseButton,
  Button,
  EmptyState,
  FilterPill,
  PageHeader,
  SegmentedTabs,
  Surface,
} from "@/components/ui/primitives";

type DaysOption = "7" | "14" | "30";
type CalendarKind = "" | "movie" | "series";

const WINDOW_ITEMS = [
  { value: "7", label: "7 Days" },
  { value: "14", label: "14 Days" },
  { value: "30", label: "30 Days" },
] as const;

function formatDateHeading(isoDate: string): string {
  const now = new Date();
  const todayIso = now.toISOString().slice(0, 10);
  const tomorrow = new Date(now.getTime() + 86_400_000)
    .toISOString()
    .slice(0, 10);
  if (isoDate === todayIso) return "Today";
  if (isoDate === tomorrow) return "Tomorrow";
  const parsed = new Date(`${isoDate}T00:00:00Z`);
  if (Number.isNaN(parsed.getTime())) return isoDate;
  return new Intl.DateTimeFormat(undefined, {
    weekday: "short",
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  }).format(parsed);
}

function formatAirTime(isoTimestamp?: string): string {
  if (!isoTimestamp) return "";
  const dt = new Date(isoTimestamp);
  if (Number.isNaN(dt.getTime())) return "";
  return new Intl.DateTimeFormat(undefined, {
    hour: "2-digit",
    minute: "2-digit",
  }).format(dt);
}

export function CalendarPage() {
  const navigate = useNavigate();
  const { openCatalogItem, materializingId } = useMaterializeCatalog();
  const [daysStr, setDaysStr] = useState<DaysOption>("14");
  const [kindFilter, setKindFilter] = useState<CalendarKind>("");
  const [trackedOnly, setTrackedOnly] = useState(false);

  const { data, isLoading, isPlaceholderData } = useQuery({
    queryKey: ["release-calendar", daysStr, kindFilter, trackedOnly],
    queryFn: async () => {
      const { data: res } = await api.GET("/discover/calendar", {
        params: {
          query: {
            days: Number(daysStr),
            kind: kindFilter || undefined,
            trackedOnly,
          },
        },
      });
      return {
        items: res?.items ?? [],
        resultKey: `${daysStr}:${kindFilter}:${String(trackedOnly)}`,
      };
    },
    placeholderData: keepPreviousData,
  });

  const grouped = useMemo(() => {
    const groups = new Map<string, CalendarEntry[]>();
    for (const entry of data?.items ?? []) {
      const list = groups.get(entry.airDate) ?? [];
      list.push(entry);
      groups.set(entry.airDate, list);
    }
    return Array.from(groups.entries());
  }, [data?.items]);

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        icon={Calendar}
        title="Release Calendar"
        subtitle="Upcoming movies, TV episodes, and seasonal anime broadcasts"
        actions={
          <SegmentedTabs
            items={WINDOW_ITEMS}
            value={daysStr}
            onChange={setDaysStr}
            pill
            size="sm"
          />
        }
      />

      {/* Filter Strip (fixed h-9 for 0.0000 CLS) */}
      <div className="flex items-center gap-2 overflow-x-auto no-scrollbar h-9">
        <FilterPill
          active={kindFilter === "" && !trackedOnly}
          onClick={() => {
            setKindFilter("");
            setTrackedOnly(false);
          }}
        >
          All Releases
        </FilterPill>
        <FilterPill
          active={kindFilter === "movie"}
          onClick={() => setKindFilter(kindFilter === "movie" ? "" : "movie")}
        >
          Movies
        </FilterPill>
        <FilterPill
          active={kindFilter === "series"}
          onClick={() => setKindFilter(kindFilter === "series" ? "" : "series")}
        >
          TV &amp; Anime
        </FilterPill>
        <FilterPill
          active={trackedOnly}
          onClick={() => setTrackedOnly((v) => !v)}
        >
          In Library
        </FilterPill>
      </div>

      {isLoading ? (
        <div className="space-y-6">
          {(["cal-g1", "cal-g2"] as const).map((groupKey) => (
            <div key={groupKey} className="space-y-3">
              <div className="h-5 w-32 rounded aether-skeleton" />
              <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
                <div className="h-[84px] rounded-2xl aether-skeleton" />
                <div className="h-[84px] rounded-2xl aether-skeleton" />
              </div>
            </div>
          ))}
        </div>
      ) : grouped.length === 0 ? (
        <EmptyState
          icon={Calendar}
          message="No upcoming releases in this window. Sync the local catalog or enable AniList in Sources & Add-ons."
          action={
            <Button
              variant="surface"
              size="sm"
              onClick={() => void navigate({ to: "/sources" })}
            >
              Configure Sources
            </Button>
          }
        />
      ) : (
        <div
          key={data?.resultKey}
          className={cn(
            "space-y-8 transition-opacity duration-150 ease-[var(--ease-silky)]",
            isPlaceholderData ? "opacity-60" : "opacity-100",
          )}
        >
          {grouped.map(([dateKey, entries]) => (
            <section key={dateKey} className="space-y-3">
              <div className="flex items-center gap-2">
                <h2 className="text-sm font-semibold">
                  {formatDateHeading(dateKey)}
                </h2>
                <Badge tone="neutral" shape="pill" mono>
                  {entries.length}
                </Badge>
              </div>
              <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
                {entries.map((entry) => {
                  const airTime = formatAirTime(entry.airTimestamp);
                  const busy = materializingId === entry.id;
                  return (
                    <Surface
                      key={entry.id}
                      variant="card"
                      radius="2xl"
                      padding="none"
                      interactive
                      className={cn(
                        "relative p-3 flex items-center gap-3.5",
                        busy && "opacity-70",
                      )}
                    >
                      <BaseButton
                        type="button"
                        disabled={busy}
                        aria-label={entry.title}
                        onClick={() => void openCatalogItem(entry)}
                        className="absolute inset-0 z-10 rounded-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-focus cursor-pointer"
                      />
                      <div className="w-12 aspect-[2/3] rounded-xl overflow-hidden shrink-0 border border-line pointer-events-none">
                        <MediaArt
                          src={entry.posterUrl}
                          alt={entry.title}
                          aspect="poster"
                          className="w-full h-full"
                        />
                      </div>
                      <div className="flex-1 min-w-0 space-y-1 pointer-events-none">
                        <div className="flex flex-wrap items-center gap-1.5 min-w-0">
                          <span className="text-xs font-semibold truncate">
                            {entry.title}
                          </span>
                          {entry.episodeLabel && (
                            <Badge tone="accent" shape="tag" mono>
                              {entry.episodeLabel}
                            </Badge>
                          )}
                          {entry.hasLocalFile ? (
                            <Badge tone="success" shape="tag" mono>
                              On Server
                            </Badge>
                          ) : entry.inLibrary ? (
                            <Badge tone="info" shape="tag" mono>
                              In Library
                            </Badge>
                          ) : null}
                        </div>
                        {entry.overview && (
                          <p className="text-[11px] text-ink-muted line-clamp-1">
                            {entry.overview}
                          </p>
                        )}
                        <div className="font-mono tabular-nums text-[10px] text-ink-subtle truncate">
                          {entry.sourceName} ·{" "}
                          {entry.kind === "movie" ? "Movie" : "Series"}
                          {typeof entry.rating === "number" && entry.rating > 0
                            ? ` · ★ ${entry.rating.toFixed(1)}`
                            : ""}
                          {airTime ? ` · ${airTime}` : ""}
                        </div>
                      </div>
                    </Surface>
                  );
                })}
              </div>
            </section>
          ))}
        </div>
      )}
    </div>
  );
}
