import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Clock, PlayFill } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { MediaArt } from "@/components/media/MediaArt";
import {
  BaseButton,
  Button,
  EmptyState,
  PageHeader,
  ProgressBar,
  Surface,
} from "@/components/ui/primitives";
import { surfaceVariants } from "@/components/ui/variants";

export function ContinuePage() {
  const queryClient = useQueryClient();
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
      <PageHeader
        icon={Clock}
        title="Continue Watching"
        subtitle="Resume in-progress movies and episodes synced across devices"
      />

      {/* IN PROGRESS */}
      <section className="space-y-4">
        <h2 className="text-sm font-semibold">In Progress</h2>
        {loadingCW ? (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
            {(["cw-sk-1", "cw-sk-2"] as const).map((key) => (
              <Surface
                key={key}
                variant="card"
                radius="2xl"
                padding="none"
                className="overflow-hidden flex flex-col"
              >
                <div className="aspect-[16/9] aether-skeleton" />
                <div className="h-1 w-full bg-surface-active" />
                <div className="p-3 flex items-center justify-between gap-2">
                  <div className="h-6 w-20 rounded-full aether-skeleton" />
                  <div className="h-6 w-24 rounded-xl aether-skeleton" />
                </div>
              </Surface>
            ))}
          </div>
        ) : continueList.length === 0 ? (
          <EmptyState
            className="p-10"
            message="Nothing currently in progress. Start playing any title to track resume progress here."
          />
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
                <Surface
                  key={`${cw.media.id}-${cw.episode?.id ?? "movie"}`}
                  variant="card"
                  radius="2xl"
                  padding="none"
                  className="overflow-hidden flex flex-col"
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
                    <div className="absolute inset-0 bg-gradient-to-t from-canvas via-canvas/30 to-transparent" />
                    <div className="absolute bottom-3 left-3.5 right-3.5">
                      <div className="text-sm font-semibold truncate">
                        {cw.media.title}
                      </div>
                      <div className="font-mono tabular-nums text-[10px] text-ink-muted">
                        {cw.episode
                          ? `S${String(cw.episode.seasonNumber).padStart(2, "0")}E${String(cw.episode.episodeNumber).padStart(2, "0")} · ${cw.episode.title}`
                          : `${pct}% watched`}
                      </div>
                    </div>
                  </div>
                  <ProgressBar
                    value={pct}
                    size="sm"
                    ariaLabel={`${cw.media.title} progress`}
                  />
                  <div className="p-3 flex items-center justify-between gap-2">
                    <Button
                      variant="accent"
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
                </Surface>
              );
            })}
          </div>
        )}
      </section>

      {/* NEXT UP */}
      <section className="space-y-4">
        <h2 className="text-sm font-semibold">Next Up Episodes</h2>
        {loadingNext ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
            {(["nx-sk-1", "nx-sk-2", "nx-sk-3", "nx-sk-4"] as const).map(
              (key) => (
                <Surface
                  key={key}
                  variant="card"
                  radius="2xl"
                  padding="none"
                  className="overflow-hidden"
                >
                  <div className="aspect-[16/9] aether-skeleton" />
                  <div className="p-3 space-y-1.5">
                    <div className="h-4 w-2/3 rounded aether-skeleton" />
                    <div className="h-[15px] w-4/5 rounded aether-skeleton" />
                  </div>
                </Surface>
              ),
            )}
          </div>
        ) : nextUpList.length === 0 ? (
          <EmptyState
            className="p-8"
            message="No upcoming episodes queued yet."
          />
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
            {nextUpList.map((n) => (
              <BaseButton
                key={n.episode.id}
                type="button"
                onClick={() =>
                  void launchMedia(n.media, { episode: n.episode })
                }
                className={surfaceVariants({
                  variant: "card",
                  radius: "2xl",
                  padding: "none",
                  interactive: true,
                  className:
                    "group text-left overflow-hidden focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus cursor-pointer",
                })}
              >
                <div className="relative aspect-[16/9] overflow-hidden">
                  <MediaArt
                    src={n.episode.stillUrl || n.media.backdropUrl}
                    alt={n.episode.title}
                    accentColor={n.media.accentColor}
                    aspect="still"
                    className="aether-media-zoom w-full h-full"
                  />
                </div>
                <div className="p-3">
                  <div className="text-xs font-semibold truncate">
                    {n.media.title}
                  </div>
                  <div className="font-mono tabular-nums text-[10px] text-ink-muted truncate">
                    S{String(n.episode.seasonNumber).padStart(2, "0")}E
                    {String(n.episode.episodeNumber).padStart(2, "0")} ·{" "}
                    {n.episode.title}
                  </div>
                </div>
              </BaseButton>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
