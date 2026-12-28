import { useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { toast } from "sonner";
import { appStore, pushServerLog } from "@/state/store";
import type { ServerTelemetry } from "@/api/client";

interface RawSSEEnvelope {
  type: string;
  payload: unknown;
  timestamp: string;
}

export function useAetherSSE() {
  const accessToken = useStore(appStore, (s) => s.accessToken);
  const queryClient = useQueryClient();

  useEffect(() => {
    if (!accessToken) {
      appStore.setState((prev) => ({ ...prev, sseConnected: false }));
      return;
    }

    const url = `/stream/events?token=${encodeURIComponent(accessToken)}`;
    const es = new EventSource(url);

    es.onopen = () => {
      appStore.setState((prev) => ({ ...prev, sseConnected: true }));
    };

    es.onerror = () => {
      appStore.setState((prev) => ({ ...prev, sseConnected: false }));
    };

    const onTelemetry = (ev: MessageEvent<string>) => {
      try {
        const envelope = JSON.parse(ev.data) as RawSSEEnvelope;
        const snap = envelope.payload as ServerTelemetry;
        queryClient.setQueryData(["server", "telemetry"], snap);
        appStore.setState((prev) => ({
          ...prev,
          sseConnected: true,
          telemetryHistory: [
            ...prev.telemetryHistory.slice(-19),
            {
              cpu: Math.round(snap.cpuPercent),
              mem: Math.round(snap.memoryPercent),
              streams: snap.activeStreams?.length ?? 0,
              ts: Date.now(),
            },
          ],
        }));
      } catch {
        // Ignore malformed frame.
      }
    };

    const onItemReady = (ev: MessageEvent<string>) => {
      try {
        const envelope = JSON.parse(ev.data) as RawSSEEnvelope;
        const payload = envelope.payload as {
          title?: string;
          mediaItemId?: string;
        };
        pushServerLog(
          `Media ready: ${payload.title ?? payload.mediaItemId ?? "item"}`,
        );
        appStore.setState((prev) => ({ ...prev, activeScanMessage: null }));
        void queryClient.invalidateQueries({ queryKey: ["home"] });
        void queryClient.invalidateQueries({ queryKey: ["media"] });
        void queryClient.invalidateQueries({ queryKey: ["libraries"] });
        if (payload.title) {
          toast.success(`Indexed "${payload.title}"`);
        }
      } catch {
        // Ignore malformed frame.
      }
    };

    const onScanProgress = (ev: MessageEvent<string>) => {
      try {
        const envelope = JSON.parse(ev.data) as RawSSEEnvelope;
        const payload = envelope.payload as {
          message?: string;
          libraryId?: string;
          status?: string;
        };
        const msg = payload.message || payload.status || "Scanning library...";
        appStore.setState((prev) => ({ ...prev, activeScanMessage: msg }));
        pushServerLog(`Scan: ${msg}`);
      } catch {
        // Ignore malformed frame.
      }
    };

    const onStreamStopped = (ev: MessageEvent<string>) => {
      try {
        const envelope = JSON.parse(ev.data) as RawSSEEnvelope;
        const payload = envelope.payload as { streamId?: string };
        pushServerLog(`Stream stopped: ${payload.streamId ?? "session"}`);
        void queryClient.invalidateQueries({
          queryKey: ["server", "telemetry"],
        });
      } catch {
        // Ignore malformed frame.
      }
    };

    const onWatchParty = (ev: MessageEvent<string>) => {
      try {
        const envelope = JSON.parse(ev.data) as RawSSEEnvelope;
        window.dispatchEvent(
          new CustomEvent("aether:watch_party", {
            detail: { type: envelope.type, payload: envelope.payload },
          }),
        );
      } catch {
        // Ignore malformed frame.
      }
    };

    es.addEventListener("server.telemetry", onTelemetry as EventListener);
    es.addEventListener("library.item_ready", onItemReady as EventListener);
    es.addEventListener(
      "library.scan_progress",
      onScanProgress as EventListener,
    );
    es.addEventListener(
      "server.stream_stopped",
      onStreamStopped as EventListener,
    );
    es.addEventListener("watch_party.state", onWatchParty as EventListener);
    es.addEventListener("watch_party.joined", onWatchParty as EventListener);
    es.addEventListener("watch_party.left", onWatchParty as EventListener);
    es.addEventListener("watch_party.closed", onWatchParty as EventListener);

    return () => {
      es.close();
      appStore.setState((prev) => ({ ...prev, sseConnected: false }));
    };
  }, [accessToken, queryClient]);
}
