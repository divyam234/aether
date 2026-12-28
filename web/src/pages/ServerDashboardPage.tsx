import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Cpu, Pulse, Signal, Terminal, Xmark } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";
import { appStore } from "@/state/store";
import { Button } from "@/components/ui/primitives";

function Sparkline({
  values,
  color,
  max = 100,
}: {
  values: number[];
  color: string;
  max?: number;
}) {
  const safe = values.length > 1 ? values : [0, values[0] ?? 0];
  const width = 220;
  const height = 44;
  const points = safe
    .map((v, i) => {
      const x = (i / (safe.length - 1)) * width;
      const y = height - Math.min(1, Math.max(0, v / max)) * (height - 6) - 3;
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    })
    .join(" ");
  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      className="w-full h-11 overflow-visible"
    >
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
  const accent = useStore(appStore, (s) => s.accent);
  const sseConnected = useStore(appStore, (s) => s.sseConnected);
  const telemetryHistory = useStore(appStore, (s) => s.telemetryHistory);
  const serverLogs = useStore(appStore, (s) => s.serverLogs);

  const { data: telemetry } = useQuery({
    queryKey: ["server", "telemetry"],
    queryFn: async () => {
      const { data } = await api.GET("/server/telemetry");
      return data ?? null;
    },
    refetchInterval: 5_000,
  });

  const { data: jobsData } = useQuery({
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
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
            <Pulse className="w-5 h-5" style={{ color: accent }} /> Server
            Dashboard
          </h1>
          <p className="font-mono text-[11px] text-white/45 mt-1">
            Live SSE telemetry · Uptime{" "}
            {formatUptime(telemetry?.uptimeSeconds ?? 0)} ·{" "}
            {telemetry?.goroutines ?? 0} goroutines
          </p>
        </div>
        <span
          className={`px-3 py-1 rounded-full border font-mono text-[11px] flex items-center gap-2 ${
            sseConnected
              ? "bg-emerald-500/10 border-emerald-400/25 text-emerald-400"
              : "bg-amber-500/10 border-amber-400/25 text-amber-300"
          }`}
        >
          <span
            className={`w-2 h-2 rounded-full ${
              sseConnected ? "bg-emerald-400 animate-pulse" : "bg-amber-400"
            }`}
          />
          {sseConnected ? "SSE Live" : "Reconnecting"}
        </span>
      </div>

      {/* KPI SPARKLINE CARDS */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        <div className="p-5 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-3">
          <div className="flex items-center justify-between text-xs text-white/55">
            <span className="flex items-center gap-2">
              <Cpu className="w-4 h-4 text-sky-400" /> CPU Usage
            </span>
            <span className="font-mono text-lg font-bold text-white">
              {(telemetry?.cpuPercent ?? 0).toFixed(1)}%
            </span>
          </div>
          <Sparkline values={cpuSeries} color="#38BDF8" max={100} />
        </div>

        <div className="p-5 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-3">
          <div className="flex items-center justify-between text-xs text-white/55">
            <span>Memory</span>
            <span className="font-mono text-lg font-bold text-white">
              {(telemetry?.memoryPercent ?? 0).toFixed(1)}%
            </span>
          </div>
          <Sparkline values={memSeries} color="#10B981" max={100} />
          <div className="font-mono text-[10px] text-white/40">
            {formatBytes(telemetry?.memoryUsedBytes ?? 0)} /{" "}
            {formatBytes(telemetry?.memoryTotalBytes ?? 0)}
          </div>
        </div>

        <div className="p-5 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-3">
          <div className="flex items-center justify-between text-xs text-white/55">
            <span className="flex items-center gap-2">
              <Signal className="w-4 h-4 text-amber-400" /> Active Streams
            </span>
            <span className="font-mono text-lg font-bold text-white">
              {activeStreams.length}
            </span>
          </div>
          <Sparkline
            values={streamSeries}
            color="#F59E0B"
            max={Math.max(4, ...streamSeries)}
          />
          <div className="font-mono text-[10px] text-white/40">
            Jobs: {jobsData?.activeCount ?? 0} active ·{" "}
            {jobsData?.pendingCount ?? 0} pending
          </div>
        </div>
      </div>

      {/* ACTIVE STREAMS */}
      <section className="space-y-3">
        <h2 className="text-sm font-semibold">Active Playback Sessions</h2>
        {activeStreams.length === 0 ? (
          <div className="p-8 rounded-2xl bg-[#09090B] border border-white/[0.08] text-center text-xs text-white/45">
            No active streams right now.
          </div>
        ) : (
          <div className="space-y-2.5">
            {activeStreams.map((st) => (
              <div
                key={st.streamId}
                className="p-4 rounded-2xl bg-[#09090B] border border-white/[0.08] flex flex-wrap items-center justify-between gap-4"
              >
                <div>
                  <div className="text-sm font-semibold">{st.title}</div>
                  <div className="font-mono text-[10px] text-white/45">
                    {st.playbackMode} · {st.clientIp} ·{" "}
                    {formatBytes(st.bytesServed)} served
                  </div>
                </div>
                <Button
                  variant="danger"
                  size="xs"
                  onClick={() => stopStream.mutate(st.streamId)}
                >
                  <Xmark className="w-3.5 h-3.5" /> Stop Stream
                </Button>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* BACKGROUND JOBS & SSE LOG */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <section className="p-5 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">RiverPro Job Queue</h2>
            <span className="font-mono text-[10px] text-white/45">
              {jobs.length} recent
            </span>
          </div>
          {jobs.length === 0 ? (
            <div className="py-6 text-center text-xs text-white/40">
              Queue is idle.
            </div>
          ) : (
            <div className="space-y-2 max-h-64 overflow-y-auto">
              {jobs.slice(0, 15).map((job) => (
                <div
                  key={job.id}
                  className="p-2.5 rounded-xl bg-black border border-white/[0.06] flex items-center justify-between gap-3 font-mono text-[11px]"
                >
                  <span className="truncate text-white/85">{job.kind}</span>
                  <span className="text-[10px] text-white/45 shrink-0">
                    {job.queue} · {job.state}
                  </span>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="p-5 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-3">
          <div className="flex items-center gap-2">
            <Terminal className="w-4 h-4 text-white/55" />
            <h2 className="text-sm font-semibold">Live SSE Event Stream</h2>
          </div>
          {serverLogs.length === 0 ? (
            <div className="py-6 text-center text-xs text-white/40">
              Listening for server.telemetry, library scans, and stream events…
            </div>
          ) : (
            <div className="space-y-1.5 max-h-64 overflow-y-auto font-mono text-[11px]">
              {serverLogs.map((log) => (
                <div key={log.id} className="flex gap-2.5 text-white/70">
                  <span className="text-white/35 shrink-0">{log.time}</span>
                  <span className="truncate">{log.message}</span>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
