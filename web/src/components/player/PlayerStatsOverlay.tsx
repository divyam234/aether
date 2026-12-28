import type { StreamSource } from "@/api/client";
import { Surface } from "@/components/ui/primitives";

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
}: {
  stream: StreamSource;
  currentTime: number;
  duration: number;
  speed: number;
  browserAudioLabel?: string;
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
        <dt className="text-ink-subtle">Position</dt>
        <dd>
          {formatClock(currentTime)} / {formatClock(duration)} · {speed}x
        </dd>
      </dl>
    </Surface>
  );
}
