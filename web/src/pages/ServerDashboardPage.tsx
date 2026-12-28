import { useId } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Cpu, Pulse, Signal, Terminal, Xmark } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";
import { appStore } from "@/state/store";
import {
  EmptyState,
  HoldToConfirmButton,
  PageHeader,
  StatusPill,
  Surface,
  SwapLabel,
} from "@/components/ui/primitives";

function Sparkline({
  values,
  color,
  max = 100,
}: {
  values: number[];
  color: string;
  max?: number;
}) {
  const gradId = useId();
  const safe = values.length > 1 ? values : [0, values[0] ?? 0];
  const width = 220;
  const height = 44;
  const coords = safe.map((v, i) => {
    const x = (i / (safe.length - 1)) * width;
    const y = height - Math.min(1, Math.max(0, v / max)) * (height - 6) - 3;
    return { x, y };
  });
  const points = coords
    .map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`)
    .join(" ");
  const areaPoints = `0,${height} ${points} ${width},${height}`;
  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      width={width}
      height={height}
      className="w-full h-11 overflow-visible"
    >
      <defs>
        <linearGradient id={gradId} x1="0%" y1="0%" x2="0%" y2="100%">
          <stop offset="0%" stopColor={color} stopOpacity="0.22" />
          <stop offset="100%" stopColor={color} stopOpacity="0" />
        </linearGradient>
      </defs>
      <polygon fill={`url(#${gradId})`} points={areaPoints} />
      <polyline
        fill="none"
        stroke={color}
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
        points={points}
      />
    </svg>
  );
}

function formatBytes(bytes: number): string {
  if (!bytes) return "0 MB";
  const gb = bytes / (1024 * 1024 * 1024);
  if (gb >= 1) return `${gb.toFixed(2)} GB`;
  return `${Math.round(bytes / (1024 * 1024))} MB`;
}

function formatUptime(sec: number): string {
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m ${sec % 60}s`;
}

export function ServerDashboardPage() {
  const queryClient = useQueryClient();
  const sseConnected = useStore(appStore, (s) => s.sseConnected);
  const telemetryHistory = useStore(appStore, (s) => s.telemetryHistory);
  const serverLogs = useStore(appStore, (s) => s.serverLogs);

  const { data: telemetry, isLoading: loadingTelemetry } = useQuery({
    queryKey: ["server", "telemetry"],
    queryFn: async () => {
      const { data } = await api.GET("/server/telemetry");
      return data ?? null;
    },
    refetchInterval: 5_000,
  });

  const { data: jobsData, isLoading: loadingJobs } = useQuery({
    queryKey: ["server", "jobs"],
    queryFn: async () => {
      const { data } = await api.GET("/server/jobs");
      return data ?? null;
    },
    refetchInterval: 5_000,
  });

  const stopStream = useMutation({
    mutationFn: async (streamId: string) => {
      const { error } = await api.POST("/server/streams/{streamId}/stop", {
        params: { path: { streamId } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Stream terminated");
      void queryClient.invalidateQueries({ queryKey: ["server", "telemetry"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const cpuSeries = telemetryHistory.map((p) => p.cpu);
  const memSeries = telemetryHistory.map((p) => p.mem);
  const streamSeries = telemetryHistory.map((p) => p.streams);

  const activeStreams = telemetry?.activeStreams ?? [];
  const jobs = jobsData?.items ?? [];

  return (
    <div className="p-6 sm:p-10 space-y-8">
      <PageHeader
        icon={Pulse}
        title="Server Dashboard"
        subtitle={`Live SSE telemetry · Uptime ${formatUptime(telemetry?.uptimeSeconds ?? 0)} · ${telemetry?.goroutines ?? 0} goroutines`}
        subtitleMono
        actions={
          <StatusPill status={sseConnected ? "online" : "warning"}>
            <SwapLabel
              active={sseConnected ? "SSE Live" : "Reconnecting"}
              options={["SSE Live", "Reconnecting"]}
            />
          </StatusPill>
        }
      />

      {/* KPI SPARKLINE CARDS */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        <Surface variant="card" radius="3xl" padding="md" className="space-y-3">
          <div className="flex items-center justify-between text-xs text-ink-muted">
            <span className="flex items-center gap-2">
              <Cpu className="w-4 h-4 text-info" /> CPU Usage
            </span>
            {loadingTelemetry ? (
              <div className="h-7 w-[6ch] rounded aether-skeleton" />
            ) : (
              <span className="font-mono tabular-nums text-lg font-bold text-ink min-w-[6ch] text-right">
                {(telemetry?.cpuPercent ?? 0).toFixed(1)}%
              </span>
            )}
          </div>
          <Sparkline values={cpuSeries} color="var(--color-info)" max={100} />
        </Surface>

        <Surface variant="card" radius="3xl" padding="md" className="space-y-3">
          <div className="flex items-center justify-between text-xs text-ink-muted">
            <span>Memory</span>
            {loadingTelemetry ? (
              <div className="h-7 w-[6ch] rounded aether-skeleton" />
            ) : (
              <span className="font-mono tabular-nums text-lg font-bold text-ink min-w-[6ch] text-right">
                {(telemetry?.memoryPercent ?? 0).toFixed(1)}%
              </span>
            )}
          </div>
          <Sparkline
            values={memSeries}
            color="var(--color-success-solid)"
            max={100}
          />
          {loadingTelemetry ? (
            <div className="h-[15px] w-28 rounded aether-skeleton" />
          ) : (
            <div className="font-mono tabular-nums text-[10px] text-ink-faint">
              {formatBytes(telemetry?.memoryUsedBytes ?? 0)} /{" "}
              {formatBytes(telemetry?.memoryTotalBytes ?? 0)}
            </div>
          )}
        </Surface>

        <Surface variant="card" radius="3xl" padding="md" className="space-y-3">
          <div className="flex items-center justify-between text-xs text-ink-muted">
            <span className="flex items-center gap-2">
              <Signal className="w-4 h-4 text-warning-solid" /> Active Streams
            </span>
            {loadingTelemetry ? (
              <div className="h-7 w-[3ch] rounded aether-skeleton" />
            ) : (
              <span className="font-mono tabular-nums text-lg font-bold text-ink min-w-[3ch] text-right">
                {activeStreams.length}
              </span>
            )}
          </div>
          <Sparkline
            values={streamSeries}
            color="var(--color-warning-solid)"
            max={Math.max(4, ...streamSeries)}
          />
          {loadingJobs ? (
            <div className="h-[15px] w-36 rounded aether-skeleton" />
          ) : (
            <div className="font-mono tabular-nums text-[10px] text-ink-faint">
              Jobs: {jobsData?.activeCount ?? 0} active ·{" "}
              {jobsData?.pendingCount ?? 0} pending
            </div>
          )}
        </Surface>
      </div>

      {/* ACTIVE STREAMS */}
      <section className="space-y-3">
        <h2 className="text-sm font-semibold">Active Playback Sessions</h2>
        {activeStreams.length === 0 ? (
          <EmptyState className="p-8" message="No active streams right now." />
        ) : (
          <div className="space-y-2.5">
            {activeStreams.map((st) => (
              <Surface
                key={st.streamId}
                variant="card"
                radius="2xl"
                padding="none"
                className="p-4 flex flex-wrap items-center justify-between gap-4"
              >
                <div>
                  <div className="text-sm font-semibold">{st.title}</div>
                  <div className="font-mono tabular-nums text-[10px] text-ink-subtle">
                    {st.playbackMode} · {st.clientIp} ·{" "}
                    {formatBytes(st.bytesServed)} served
                  </div>
                </div>
                <HoldToConfirmButton
                  disabled={stopStream.isPending}
                  onConfirm={() => stopStream.mutate(st.streamId)}
                  hint="Hold to stop stream"
                >
                  <Xmark className="w-3.5 h-3.5" /> Hold to Stop
                </HoldToConfirmButton>
              </Surface>
            ))}
          </div>
        )}
      </section>

      {/* BACKGROUND JOBS & SSE LOG */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <Surface variant="card" radius="3xl" padding="md" className="space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">RiverPro Job Queue</h2>
            <span className="font-mono tabular-nums text-[10px] text-ink-subtle">
              {jobs.length} recent
            </span>
          </div>
          {jobs.length === 0 ? (
            <div className="py-6 text-center text-xs text-ink-faint">
              Queue is idle.
            </div>
          ) : (
            <div className="space-y-2 max-h-64 overflow-y-auto">
              {jobs.slice(0, 15).map((job) => (
                <Surface
                  key={job.id}
                  variant="inset"
                  radius="xl"
                  padding="none"
                  className="p-2.5 flex items-center justify-between gap-3 font-mono text-[11px]"
                >
                  <span className="truncate text-ink-secondary">
                    {job.kind}
                  </span>
                  <span className="text-[10px] text-ink-subtle shrink-0">
                    {job.queue} · {job.state}
                  </span>
                </Surface>
              ))}
            </div>
          )}
        </Surface>

        <Surface variant="card" radius="3xl" padding="md" className="space-y-3">
          <div className="flex items-center gap-2">
            <Terminal className="w-4 h-4 text-ink-muted" />
            <h2 className="text-sm font-semibold">Live SSE Event Stream</h2>
          </div>
          {serverLogs.length === 0 ? (
            <div className="py-6 text-center text-xs text-ink-faint">
              Listening for server.telemetry, library scans, and stream events…
            </div>
          ) : (
            <div className="space-y-1.5 max-h-64 overflow-y-auto font-mono tabular-nums text-[11px]">
              {serverLogs.map((log) => (
                <div key={log.id} className="flex gap-2.5 text-ink-secondary">
                  <span className="text-ink-faint shrink-0">{log.time}</span>
                  <span className="truncate">{log.message}</span>
                </div>
              ))}
            </div>
          )}
        </Surface>
      </div>
    </div>
  );
}
