import { useCallback, useState } from "react";
import { toast } from "sonner";
import {
  api,
  extractErrorMessage,
  type Episode,
  type MediaItem,
  type StreamSource,
} from "@/api/client";
import { openPlayer } from "@/state/store";

export function usePlaybackLauncher() {
  const [launchingId, setLaunchingId] = useState<string | null>(null);

  const launchMedia = useCallback(
    async (
      media: MediaItem,
      opts?: {
        episode?: Episode;
        preferredStream?: StreamSource;
        startPositionSeconds?: number;
        watchPartyCode?: string;
      },
    ) => {
      setLaunchingId(opts?.episode?.id ?? media.id);
      try {
        const { data, error } = await api.GET("/media/{mediaId}/streams", {
          params: {
            path: { mediaId: media.id },
            query: opts?.episode ? { episodeId: opts.episode.id } : undefined,
          },
        });
        if (error) {
          toast.error(extractErrorMessage(error, "Failed to resolve streams"));
          return;
        }
        const streams = data?.streams ?? [];
        const chosen = opts?.preferredStream ?? streams[0];
        if (!chosen) {
          toast.error(
            "No playable local or add-on streams available for this title",
          );
          return;
        }
        openPlayer({
          media,
          episode: opts?.episode,
          stream: chosen,
          allStreams: streams.length > 0 ? streams : [chosen],
          startPositionSeconds: opts?.startPositionSeconds,
          watchPartyCode: opts?.watchPartyCode,
        });
      } catch (err) {
        toast.error(extractErrorMessage(err, "Failed to start playback"));
      } finally {
        setLaunchingId(null);
      }
    },
    [],
  );

  return { launchMedia, launchingId };
}
