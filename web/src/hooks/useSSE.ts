import { useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { toast } from "sonner";
import {
  appStore,
  appendTelemetryPoint,
  emitWatchPartyEvent,
  pushServerLog,
  setActiveScanMessage,
  setSseConnected,
  type WatchPartyEvent,
} from "@/state/store";
import type { ServerTelemetry } from "@/api/client";
import { resolveServerUrl } from "@/api/origin";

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
      setSseConnected(false);
      return;
    }

    const url = resolveServerUrl(
      `/stream/events?token=${encodeURIComponent(accessToken)}`,
    );
    const es = new EventSource(url);

    es.onopen = () => {
      setSseConnected(true);
    };

    es.onerror = () => {
      setSseConnected(false);
    };

    const onTelemetry = (ev: MessageEvent<string>) => {
      try {
        const envelope = JSON.parse(ev.data) as RawSSEEnvelope;
        const snap = envelope.payload as ServerTelemetry;
        queryClient.setQueryData(["server", "telemetry"], snap);
        appendTelemetryPoint({
          cpu: Math.round(snap.cpuPercent),
          mem: Math.round(snap.memoryPercent),
          streams: snap.activeStreams?.length ?? 0,
          ts: Date.now(),
        });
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
        setActiveScanMessage(null);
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
        setActiveScanMessage(msg);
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
        emitWatchPartyEvent({
          type: envelope.type as WatchPartyEvent["type"],
          payload: (envelope.payload ?? {}) as Record<string, unknown>,
        });
      } catch {
        // Ignore malformed frame.
      }
    };

    const onCatalogSynced = (ev: MessageEvent<string>) => {
      try {
        const envelope = JSON.parse(ev.data) as RawSSEEnvelope;
        const payload = envelope.payload as {
          mode?: string;
          recordsApplied?: number;
        };
        pushServerLog(
          `Catalog synced (${payload.mode ?? "sync"}, ${payload.recordsApplied ?? 0} records)`,
        );
        void queryClient.invalidateQueries({
          queryKey: ["catalog-sync-status"],
        });
        void queryClient.invalidateQueries({ queryKey: ["discover-explore"] });
        void queryClient.invalidateQueries({ queryKey: ["release-calendar"] });
        void queryClient.invalidateQueries({ queryKey: ["catalog-browse"] });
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
    es.addEventListener("catalog.synced", onCatalogSynced as EventListener);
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
      setSseConnected(false);
    };
  }, [accessToken, queryClient]);
}
