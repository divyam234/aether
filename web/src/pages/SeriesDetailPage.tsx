import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Check, PlayFill } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage, type Episode } from "@/api/client";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { MediaArt } from "@/components/media/MediaArt";
import {
  BaseButton,
  Button,
  EmptyState,
  FilterPill,
  Surface,
} from "@/components/ui/primitives";

export function SeriesDetailPage({ mediaId }: { mediaId: string }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { launchMedia } = usePlaybackLauncher();
  const [selectedSeasonNum, setSelectedSeasonNum] = useState<number | null>(
    null,
  );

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

  const { item, seasons } = detail;
  const activeSeason =
    seasons.find((s) => s.seasonNumber === selectedSeasonNum) ??
    seasons[0] ??
    null;
  const episodes: Episode[] = activeSeason?.episodes ?? [];

  return (
    <div className="pb-20">
      {/* HERO */}
      <div className="relative min-h-[380px] sm:min-h-[440px] flex items-end overflow-hidden">
        <MediaArt
          src={item.backdropUrl || item.posterUrl}
          alt={item.title}
          accentColor={item.accentColor}
          aspect="backdrop"
          className="absolute inset-0 w-full h-full"
        />
        <div className="absolute inset-0 bg-gradient-to-r from-canvas via-canvas/75 to-canvas/25" />
        <div className="absolute inset-0 bg-gradient-to-t from-canvas via-canvas/35 to-transparent" />

        <div className="relative z-10 w-full p-6 sm:p-10 lg:p-12 space-y-5">
          <BaseButton
            type="button"
            onClick={() => void navigate({ to: "/tv" })}
            className="group inline-flex items-center gap-2 text-xs text-ink-muted hover:text-ink transition-colors duration-150 aether-press cursor-pointer"
          >
            <ArrowLeft className="w-4 h-4 aether-nudge-left" /> Back to TV &amp;
            Anime
          </BaseButton>

          <div className="max-w-2xl space-y-3">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-mono tabular-nums text-xs text-ink-muted">
                {item.releaseYear ?? "—"} · {seasons.length}{" "}
                {seasons.length === 1 ? "Season" : "Seasons"}
              </span>
              {typeof item.rating === "number" && item.rating > 0 && (
                <span className="font-mono tabular-nums text-xs text-warning">
                  ★ {item.rating.toFixed(1)}
                </span>
              )}
            </div>
            <h1 className="text-3xl sm:text-5xl font-bold tracking-tight">
              {item.title}
            </h1>
            {item.overview && (
              <p className="text-xs sm:text-sm text-ink-secondary leading-relaxed">
                {item.overview}
              </p>
            )}
            {episodes[0] && (
              <div className="pt-2">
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
              </div>
            )}
          </div>
        </div>
      </div>

      {/* SEASONS & EPISODES */}
      <div className="px-6 sm:px-10 lg:px-12 space-y-6 mt-6">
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
                  <div className="flex-1 min-w-0 space-y-1">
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
                  <Button
                    variant="ghost"
                    size="xs"
                    className="relative z-20"
                    onClick={() =>
                      markEpisodePlayed.mutate({
                        episodeId: ep.id,
                        played: true,
                      })
                    }
                  >
                    <Check className="w-3.5 h-3.5" /> Mark Watched
                  </Button>
                </Surface>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
