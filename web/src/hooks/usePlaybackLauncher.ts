import { useCallback, useRef } from "react";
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
  const launchingRef = useRef(false);

  const launchMedia = useCallback(
    async (
      media: MediaItem,
      opts?: {
        episode?: Episode;
        preferredStream?: StreamSource;
        startPositionSeconds?: number;
        watchPartyCode?: string;
        forceRemux?: boolean;
      },
    ) => {
      if (launchingRef.current) return;
      launchingRef.current = true;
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
        if (chosen.playbackMode === "external") {
          window.open(chosen.url, "_blank", "noopener,noreferrer");
          toast(`Opened external stream from ${chosen.providerName}`);
          return;
        }
        const effectiveStream: StreamSource =
          opts?.forceRemux && chosen.remuxUrl
            ? { ...chosen, playbackMode: "remux" }
            : chosen;
        openPlayer({
          media,
          episode: opts?.episode,
          stream: effectiveStream,
          allStreams: streams.length > 0 ? streams : [effectiveStream],
          startPositionSeconds: opts?.startPositionSeconds,
          watchPartyCode: opts?.watchPartyCode,
        });
      } catch (err) {
        toast.error(extractErrorMessage(err, "Failed to start playback"));
      } finally {
        launchingRef.current = false;
      }
    },
    [],
  );

  return { launchMedia };
}
