import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Check, Clock, PlayFill } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";
import { appStore } from "@/state/store";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { MediaArt } from "@/components/media/MediaArt";
import { Button } from "@/components/ui/primitives";

export function ContinuePage() {
  const queryClient = useQueryClient();
  const accent = useStore(appStore, (s) => s.accent);
  const { launchMedia } = usePlaybackLauncher();

  const { data: continueList = [], isLoading: loadingCW } = useQuery({
    queryKey: ["playback", "continue-watching"],
    queryFn: async () => {
      const { data } = await api.GET("/playback/continue-watching");
      return data?.items ?? [];
    },
  });

  const { data: nextUpList = [], isLoading: loadingNext } = useQuery({
    queryKey: ["playback", "next-up"],
    queryFn: async () => {
      const { data } = await api.GET("/playback/next-up");
      return data?.items ?? [];
    },
  });

  const markPlayed = useMutation({
    mutationFn: async ({
      mediaItemId,
      episodeId,
    }: {
      mediaItemId: string;
      episodeId?: string;
    }) => {
      const { error } = await api.POST("/playback/played", {
        body: { mediaItemId, episodeId, played: true },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Marked as watched");
      void queryClient.invalidateQueries({ queryKey: ["playback"] });
      void queryClient.invalidateQueries({ queryKey: ["home"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <div className="p-6 sm:p-10 space-y-10">
      <div>
        <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
          <Clock className="w-5 h-5" style={{ color: accent }} /> Continue
          Watching
        </h1>
        <p className="text-xs text-white/45 mt-1">
          Resume in-progress movies and episodes synced across devices
        </p>
      </div>

      {/* IN PROGRESS */}
      <section className="space-y-4">
        <h2 className="text-sm font-semibold">In Progress</h2>
        {loadingCW ? (
          <div className="h-40 rounded-3xl bg-[#09090B] animate-pulse" />
        ) : continueList.length === 0 ? (
          <div className="p-10 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center text-xs text-white/45">
            Nothing currently in progress. Start playing any title to track
            resume progress here.
          </div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
            {continueList.map((cw) => {
              const pct =
                cw.progress.durationSeconds > 0
                  ? Math.min(
                      100,
                      Math.round(
                        (cw.progress.positionSeconds /
                          cw.progress.durationSeconds) *
                          100,
                      ),
                    )
                  : 0;
              return (
                <div
                  key={`${cw.media.id}-${cw.episode?.id ?? "movie"}`}
                  className="rounded-2xl overflow-hidden bg-[#09090B] border border-white/[0.08] flex flex-col"
                >
                  <div className="relative aspect-[16/9]">
                    <MediaArt
                      src={
                        cw.episode?.stillUrl ||
                        cw.media.backdropUrl ||
                        cw.media.posterUrl
                      }
                      alt={cw.media.title}
                      accentColor={cw.media.accentColor}
                      aspect="backdrop"
                      className="w-full h-full"
                    />
                    <div className="absolute inset-0 bg-gradient-to-t from-black via-black/30 to-transparent" />
                    <div className="absolute bottom-3 left-3.5 right-3.5">
                      <div className="text-sm font-semibold truncate">
                        {cw.media.title}
                      </div>
                      <div className="font-mono text-[10px] text-white/60">
                        {cw.episode
                          ? `S${String(cw.episode.seasonNumber).padStart(2, "0")}E${String(cw.episode.episodeNumber).padStart(2, "0")} · ${cw.episode.title}`
                          : `${pct}% watched`}
                      </div>
                    </div>
                  </div>
                  <div className="h-1 bg-white/10">
                    <div
                      style={{ width: `${pct}%`, backgroundColor: accent }}
                      className="h-full"
                    />
                  </div>
                  <div className="p-3 flex items-center justify-between gap-2">
                    <Button
                      variant="accent"
                      accentBg={accent}
                      size="xs"
                      onClick={() =>
                        void launchMedia(cw.media, {
                          episode: cw.episode,
                          startPositionSeconds: cw.progress.positionSeconds,
                        })
                      }
                    >
                      <PlayFill className="w-3 h-3" /> Resume
                    </Button>
                    <Button
                      variant="ghost"
                      size="xs"
                      onClick={() =>
                        markPlayed.mutate({
                          mediaItemId: cw.media.id,
                          episodeId: cw.episode?.id,
                        })
                      }
                    >
                      <Check className="w-3 h-3" /> Mark Watched
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* NEXT UP */}
      <section className="space-y-4">
        <h2 className="text-sm font-semibold">Next Up Episodes</h2>
        {loadingNext ? (
          <div className="h-32 rounded-3xl bg-[#09090B] animate-pulse" />
        ) : nextUpList.length === 0 ? (
          <div className="p-8 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center text-xs text-white/45">
            No upcoming episodes queued yet.
          </div>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
            {nextUpList.map((n) => (
              <button
                key={n.episode.id}
                type="button"
                onClick={() =>
                  void launchMedia(n.media, { episode: n.episode })
                }
                className="text-left rounded-2xl overflow-hidden bg-[#09090B] border border-white/[0.08] hover:border-white/[0.22] transition-all cursor-pointer"
              >
                <div className="relative aspect-[16/9]">
                  <MediaArt
                    src={n.episode.stillUrl || n.media.backdropUrl}
                    alt={n.episode.title}
                    accentColor={n.media.accentColor}
                    aspect="still"
                    className="w-full h-full"
                  />
                </div>
                <div className="p-3">
                  <div className="text-xs font-semibold truncate">
                    {n.media.title}
                  </div>
                  <div className="font-mono text-[10px] text-white/50 truncate">
                    S{String(n.episode.seasonNumber).padStart(2, "0")}E
                    {String(n.episode.episodeNumber).padStart(2, "0")} ·{" "}
                    {n.episode.title}
                  </div>
                </div>
              </button>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
