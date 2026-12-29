import type { StreamSource } from "@/api/client";
import { Surface } from "@/components/ui/primitives";

export interface NativeVideoStats {
  backend: string;
  videoCodec: string;
  hwdecCurrent: string;
  audioCodec: string;
  audioChannels: number;
  audioSampleRate: number;
  width: number;
  height: number;
  fps: number;
  droppedFrames: number;
  videoBitrate: number;
  audioBitrate: number;
  cacheDuration: number;
}

export function formatClock(sec: number): string {
  const safe = Math.max(0, Math.floor(sec));
  const h = Math.floor(safe / 3600);
  const m = Math.floor((safe % 3600) / 60);
  const s = safe % 60;
  return `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

export function formatBitrate(bps?: number): string {
  if (!bps || bps <= 0) return "—";
  return `${(bps / 1_000_000).toFixed(1)} Mbps`;
}

export function PlayerStatsOverlay({
  stream,
  currentTime,
  duration,
  speed,
  browserAudioLabel,
  nativeStats,
}: {
  stream: StreamSource;
  currentTime: number;
  duration: number;
  speed: number;
  browserAudioLabel?: string;
  nativeStats?: NativeVideoStats | null;
}) {
  return (
    <Surface
      variant="elevated"
      radius="2xl"
      padding="none"
      className="aether-player-chip absolute top-20 left-6 z-30 p-4 bg-canvas/85 font-mono tabular-nums text-[11px] shadow-popover min-w-[260px]"
    >
      <div className="text-ink-muted text-[10px] uppercase tracking-wider mb-2">
        AETHER Telemetry · Stats for Nerds
      </div>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-success">
        <dt className="text-ink-subtle">Stream</dt>
        <dd className="truncate">
          {stream.title} ({stream.providerName} · {stream.origin}
          {stream.cached ? " · cached" : ""})
        </dd>
        {nativeStats ? (
          <>
            <dt className="text-ink-subtle">Engine</dt>
            <dd>
              {nativeStats.backend || "libmpv"} ·{" "}
              {nativeStats.hwdecCurrent || "sw"}
            </dd>
            <dt className="text-ink-subtle">Video</dt>
            <dd>
              {nativeStats.width && nativeStats.height
                ? `${nativeStats.width}×${nativeStats.height}`
                : stream.resolution || "—"}{" "}
              · {nativeStats.videoCodec || stream.videoCodec || "—"}
              {nativeStats.fps > 0
                ? ` · ${nativeStats.fps.toFixed(1)} fps`
                : ""}
              {stream.hdrFormat ? ` · ${stream.hdrFormat}` : ""}
            </dd>
            <dt className="text-ink-subtle">Audio</dt>
            <dd>
              {nativeStats.audioCodec || stream.audioCodec || "—"}
              {nativeStats.audioChannels > 0
                ? ` · ${nativeStats.audioChannels}ch`
                : ""}
              {nativeStats.audioSampleRate > 0
                ? ` · ${(nativeStats.audioSampleRate / 1000).toFixed(1)} kHz`
                : ""}
            </dd>
            <dt className="text-ink-subtle">Bitrate</dt>
            <dd>
              {formatBitrate(
                nativeStats.videoBitrate > 0
                  ? nativeStats.videoBitrate
                  : stream.bitrate,
              )}{" "}
              · {stream.container || "—"}
            </dd>
            <dt className="text-ink-subtle">Frames</dt>
            <dd>
              {nativeStats.droppedFrames} dropped ·{" "}
              {nativeStats.cacheDuration.toFixed(1)}s buffered
            </dd>
          </>
        ) : (
          <>
            <dt className="text-ink-subtle">Video</dt>
            <dd>
              {stream.resolution || "—"} · {stream.videoCodec || "—"} ·{" "}
              {stream.hdrFormat || "SDR"}
            </dd>
            <dt className="text-ink-subtle">Audio</dt>
            <dd>
              {browserAudioLabel ||
                `${stream.audioCodec || "—"} · ${stream.playbackMode}`}
            </dd>
            <dt className="text-ink-subtle">Bitrate</dt>
            <dd>
              {formatBitrate(stream.bitrate)} · {stream.container || "—"}
            </dd>
          </>
        )}
        <dt className="text-ink-subtle">Position</dt>
        <dd>
          {formatClock(currentTime)} / {formatClock(duration)} · {speed}x
        </dd>
      </dl>
    </Surface>
  );
}
