import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { ArrowLeft, Check, PlayFill } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage, type Episode } from "@/api/client";
import { appStore } from "@/state/store";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { MediaArt } from "@/components/media/MediaArt";
import { Button } from "@/components/ui/primitives";

export function SeriesDetailPage({ mediaId }: { mediaId: string }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const accent = useStore(appStore, (s) => s.accent);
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
      <div className="p-8 space-y-6 animate-pulse">
        <div className="h-[340px] rounded-3xl bg-[#09090B]" />
        <div className="h-60 rounded-3xl bg-[#09090B]" />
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
        <div className="absolute inset-0 bg-gradient-to-r from-black via-black/75 to-black/25" />
        <div className="absolute inset-0 bg-gradient-to-t from-black via-black/35 to-transparent" />

        <div className="relative z-10 w-full p-6 sm:p-10 lg:p-12 space-y-5">
          <button
            type="button"
            onClick={() => void navigate({ to: "/tv" })}
            className="inline-flex items-center gap-2 text-xs text-white/60 hover:text-white cursor-pointer"
          >
            <ArrowLeft className="w-4 h-4" /> Back to TV &amp; Anime
          </button>

          <div className="max-w-2xl space-y-3">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-mono text-xs text-white/65">
                {item.releaseYear ?? "—"} · {seasons.length}{" "}
                {seasons.length === 1 ? "Season" : "Seasons"}
              </span>
              {typeof item.rating === "number" && item.rating > 0 && (
                <span className="font-mono text-xs text-amber-300">
                  ★ {item.rating.toFixed(1)}
                </span>
              )}
            </div>
            <h1 className="text-3xl sm:text-5xl font-bold tracking-tight">
              {item.title}
            </h1>
            {item.overview && (
              <p className="text-xs sm:text-sm text-white/75 leading-relaxed">
                {item.overview}
              </p>
            )}
            {episodes[0] && (
              <div className="pt-2">
                <Button
                  variant="accent"
                  accentBg={accent}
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
          <div className="flex flex-wrap gap-2">
            {seasons.map((s) => {
              const active = activeSeason?.id === s.id;
              return (
                <button
                  key={s.id}
                  type="button"
                  onClick={() => setSelectedSeasonNum(s.seasonNumber)}
                  style={
                    active
                      ? { backgroundColor: accent, color: "#000" }
                      : undefined
                  }
                  className={`px-4 py-1.5 rounded-full text-xs font-semibold border transition-all cursor-pointer ${
                    active
                      ? "border-transparent"
                      : "bg-[#09090B] border-white/[0.09] text-white/65 hover:text-white"
                  }`}
                >
                  {s.title || `Season ${s.seasonNumber}`}
                  <span className="font-mono text-[10px] opacity-60 ml-1.5">
                    {s.episodes.length}
                  </span>
                </button>
              );
            })}
          </div>
        )}

        {episodes.length === 0 ? (
          <div className="p-10 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center text-xs text-white/45">
            No episodes indexed for this season yet.
          </div>
        ) : (
          <div className="space-y-3">
            {episodes.map((ep) => {
              const firstFile = ep.files[0];
              return (
                <div
                  key={ep.id}
                  onClick={() => void launchMedia(item, { episode: ep })}
                  className="group p-3.5 rounded-2xl bg-[#09090B] border border-white/[0.08] hover:border-white/[0.22] flex flex-col sm:flex-row items-start sm:items-center gap-4 transition-all cursor-pointer"
                >
                  <div className="relative w-full sm:w-44 aspect-[16/9] rounded-xl overflow-hidden shrink-0">
                    <MediaArt
                      src={
                        ep.stillUrl ||
                        firstFile?.thumbnailUrl ||
                        item.backdropUrl
                      }
                      alt={ep.title}
                      accentColor={item.accentColor}
                      aspect="still"
                      className="w-full h-full group-hover:scale-105 transition-transform duration-500"
                    />
                    <div className="absolute inset-0 bg-black/35 opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center">
                      <div className="w-9 h-9 rounded-full bg-white text-black flex items-center justify-center">
                        <PlayFill className="w-3.5 h-3.5 ml-0.5" />
                      </div>
                    </div>
                  </div>
                  <div className="flex-1 min-w-0 space-y-1">
                    <div className="flex items-center gap-2">
                      <span className="font-mono text-[11px] text-white/45">
                        E{String(ep.episodeNumber).padStart(2, "0")}
                      </span>
                      <span className="text-sm font-semibold truncate">
                        {ep.title}
                      </span>
                    </div>
                    {ep.overview && (
                      <p className="text-xs text-white/55 line-clamp-2">
                        {ep.overview}
                      </p>
                    )}
                    <div className="font-mono text-[10px] text-white/40">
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
                  <Button
                    variant="ghost"
                    size="xs"
                    onClick={(e) => {
                      e.stopPropagation();
                      markEpisodePlayed.mutate({
                        episodeId: ep.id,
                        played: true,
                      });
                    }}
                  >
                    <Check className="w-3.5 h-3.5" /> Mark Watched
                  </Button>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
