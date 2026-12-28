import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Video, VideoPlayer } from "@videojs/react/video";
import { HlsJsVideo } from "@videojs/react/media/hlsjs-video";
import {
  ArrowLeft,
  ArrowRotateLeft,
  ArrowRotateRight,
  ArrowsExpand,
  FileText,
  PauseFill,
  Persons,
  PlayFill,
  Sliders,
  Volume,
  VolumeOff,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import {
  api,
  extractErrorMessage,
  withStreamAuth,
  type MediaSegment,
  type StreamSource,
  type WatchPartyState,
} from "@/api/client";
import { appStore, closePlayer, switchPlayerStream } from "@/state/store";

function formatClock(sec: number): string {
  const safe = Math.max(0, Math.floor(sec));
  const h = Math.floor(safe / 3600);
  const m = Math.floor((safe % 3600) / 60);
  const s = safe % 60;
  return `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

function formatBitrate(bps?: number): string {
  if (!bps || bps <= 0) return "—";
  return `${(bps / 1_000_000).toFixed(1)} Mbps`;
}

export function AetherPlayerOverlay() {
  const player = useStore(appStore, (s) => s.player);
  const accent = useStore(appStore, (s) => s.accent);
  const subtitleSettings = useStore(appStore, (s) => s.subtitleSettings);
  const activeProfile = useStore(appStore, (s) => s.activeProfile);
  const queryClient = useQueryClient();

  const containerRef = useRef<HTMLDivElement>(null);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const hideHudTimer = useRef<number | null>(null);
  const autoSkippedRef = useRef<Set<string>>(new Set());

  const [paused, setPaused] = useState(false);
  const [muted, setMuted] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [speed, setSpeed] = useState(1);
  const [showHud, setShowHud] = useState(true);
  const [popover, setPopover] = useState<
    "audio" | "stream" | "speed" | "party" | null
  >(null);
  const [showStats, setShowStats] = useState(false);
  const [selectedSubUrl, setSelectedSubUrl] = useState<string>("");
  const [partyState, setPartyState] = useState<WatchPartyState | null>(null);
  const [joinCode, setJoinCode] = useState("");

  const { data: segmentsRes } = useQuery({
    queryKey: ["segments", player?.media.id, player?.episode?.id],
    queryFn: async () => {
      if (!player) return [];
      const { data } = await api.GET("/media/{mediaId}/segments", {
        params: {
          path: { mediaId: player.media.id },
          query: player.episode ? { episodeId: player.episode.id } : undefined,
        },
      });
      return data?.items ?? [];
    },
    enabled: !!player,
  });

  const { data: playbackInfo } = useQuery({
    queryKey: ["playback-info", player?.media.id, player?.episode?.id],
    queryFn: async () => {
      if (!player) return null;
      const { data } = await api.POST("/media/{mediaId}/playback-info", {
        params: { path: { mediaId: player.media.id } },
        body: {
          episodeId: player.episode?.id,
          supportedVideoCodecs: ["h264", "hevc", "vp9", "av1"],
          supportedAudioCodecs: ["aac", "opus", "flac", "mp3", "ac3", "eac3"],
          supportedContainers: ["mp4", "webm", "mkv"],
        },
      });
      return data ?? null;
    },
    enabled: !!player,
  });

  const segments: MediaSegment[] = useMemo(
    () => segmentsRes ?? playbackInfo?.segments ?? [],
    [segmentsRes, playbackInfo?.segments],
  );
  const subtitleTracks = playbackInfo?.recommended?.subtitleTracks ?? [];

  const selectedSubTrack = subtitleTracks.find((t) => t.url === selectedSubUrl);
  const isAssSub =
    !!selectedSubUrl &&
    (/ass|ssa/i.test(selectedSubTrack?.codec ?? "") ||
      /\.(ass|ssa)(\?|$)/i.test(selectedSubUrl));

  // Reset auto-skipped tracker when switching media or episode
  useEffect(() => {
    autoSkippedRef.current.clear();
  }, [player?.media.id, player?.episode?.id]);

  // Dynamically mount JASSUB for ASS/SSA anime subtitle rendering
  useEffect(() => {
    if (!player || !isAssSub || !selectedSubUrl) return;
    const videoEl = videoRef.current;
    if (!videoEl) return;

    let cancelled = false;
    let instance: { destroy: () => void } | null = null;

    void import("jassub")
      .then(({ default: JASSUB }) => {
        if (cancelled) return;
        instance = new JASSUB({
          video: videoEl,
          subUrl: withStreamAuth(selectedSubUrl),
        });
      })
      .catch(() => {
        if (!cancelled) {
          toast.error("ASS subtitle renderer unavailable");
        }
      });

    return () => {
      cancelled = true;
      if (instance) {
        instance.destroy();
      }
    };
  }, [player, isAssSub, selectedSubUrl]);

  const activePartyCode = partyState?.code ?? null;

  // Listen for Watch Party SSE sync events
  useEffect(() => {
    if (!activePartyCode) return;
    const partyCode = activePartyCode;

    const onWatchParty = (ev: Event) => {
      const detail = (
        ev as CustomEvent<{ type: string; payload: Record<string, unknown> }>
      ).detail;
      if (!detail || !detail.payload) return;
      const code = detail.payload.code;
      if (code !== partyCode) return;

      if (detail.type === "watch_party.closed") {
        setPartyState(null);
        toast("Watch Party closed by host");
        return;
      }

      const next = detail.payload as unknown as WatchPartyState;
      setPartyState(next);

      const v = videoRef.current;
      if (!v) return;
      if (
        typeof next.positionSeconds === "number" &&
        Math.abs(v.currentTime - next.positionSeconds) > 1.5
      ) {
        v.currentTime = next.positionSeconds;
        setCurrentTime(next.positionSeconds);
      }
      if (
        typeof next.playbackRate === "number" &&
        next.playbackRate > 0 &&
        v.playbackRate !== next.playbackRate
      ) {
        v.playbackRate = next.playbackRate;
        setSpeed(next.playbackRate);
      }
      if (next.isPlaying && v.paused) {
        void v.play();
      } else if (!next.isPlaying && !v.paused) {
        v.pause();
      }
    };

    window.addEventListener("aether:watch_party", onWatchParty);
    return () => window.removeEventListener("aether:watch_party", onWatchParty);
  }, [activePartyCode]);

  const syncProgress = useCallback(
    async (pos: number, dur: number, completed = false) => {
      if (!player || dur <= 0) return;
      await api.PUT("/playback/progress", {
        body: {
          mediaItemId: player.media.id,
          episodeId: player.episode?.id,
          positionSeconds: pos,
          durationSeconds: dur,
          completed,
        },
      });
      void queryClient.invalidateQueries({ queryKey: ["home"] });
      void queryClient.invalidateQueries({ queryKey: ["continue-watching"] });
    },
    [player, queryClient],
  );

  // Heartbeat progress every 10s
  useEffect(() => {
    if (!player) return;
    const id = window.setInterval(() => {
      const v = videoRef.current;
      if (v && !v.paused && v.duration > 0) {
        void syncProgress(
          v.currentTime,
          v.duration,
          v.currentTime / v.duration > 0.92,
        );
      }
    }, 10_000);
    return () => window.clearInterval(id);
  }, [player, syncProgress]);

  // Escape & keyboard shortcuts
  useEffect(() => {
    if (!player) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        const v = videoRef.current;
        if (v && v.duration > 0) void syncProgress(v.currentTime, v.duration);
        closePlayer();
      } else if (e.key === " ") {
        e.preventDefault();
        const v = videoRef.current;
        if (v) {
          if (v.paused) void v.play();
          else v.pause();
        }
      } else if (e.key === "ArrowLeft") {
        const v = videoRef.current;
        if (v) v.currentTime = Math.max(0, v.currentTime - 10);
      } else if (e.key === "ArrowRight") {
        const v = videoRef.current;
        if (v) v.currentTime = Math.min(v.duration || 0, v.currentTime + 10);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [player, syncProgress]);

  const bumpHud = useCallback(() => {
    setShowHud(true);
    if (hideHudTimer.current) window.clearTimeout(hideHudTimer.current);
    hideHudTimer.current = window.setTimeout(() => {
      if (!paused) setShowHud(false);
    }, 3500);
  }, [paused]);

  // Auto-skip intro/credits when enabled in active profile preferences
  useEffect(() => {
    if (!player) return;
    const seg = segments.find(
      (s) =>
        (s.kind === "intro" || s.kind === "credits") &&
        currentTime >= s.startSeconds &&
        currentTime < s.endSeconds - 1,
    );
    if (!seg || autoSkippedRef.current.has(seg.id)) return;

    const shouldSkip =
      (seg.kind === "intro" && activeProfile?.preferences?.autoSkipIntro) ||
      (seg.kind === "credits" && activeProfile?.preferences?.autoSkipCredits);
    if (!shouldSkip) return;

    const v = videoRef.current;
    if (!v) return;
    autoSkippedRef.current.add(seg.id);
    v.currentTime = seg.endSeconds;
    setCurrentTime(seg.endSeconds);
    toast(seg.kind === "intro" ? "Auto-skipped intro" : "Auto-skipped credits");
  }, [
    player,
    segments,
    currentTime,
    activeProfile?.preferences?.autoSkipIntro,
    activeProfile?.preferences?.autoSkipCredits,
  ]);

  if (!player) return null;

  const streamUrl = withStreamAuth(player.stream.url);
  const isHLS =
    player.stream.playbackMode === "hls" ||
    player.stream.url.toLowerCase().includes(".m3u8");

  const activeSkipSegment = segments.find(
    (seg) =>
      (seg.kind === "intro" ||
        seg.kind === "credits" ||
        seg.kind === "recap") &&
      currentTime >= seg.startSeconds &&
      currentTime < seg.endSeconds - 1,
  );

  const handleClose = () => {
    const v = videoRef.current;
    if (v && v.duration > 0) void syncProgress(v.currentTime, v.duration);
    closePlayer();
  };

  const handleTogglePlay = () => {
    const v = videoRef.current;
    if (!v) return;
    const willPlay = v.paused;
    if (willPlay) {
      void v.play();
    } else {
      v.pause();
      if (v.duration > 0) void syncProgress(v.currentTime, v.duration);
    }
    if (partyState) {
      void api.POST("/watch-party/{code}/state", {
        params: { path: { code: partyState.code } },
        body: {
          isPlaying: willPlay,
          positionSeconds: v.currentTime,
          playbackRate: speed,
        },
      });
    }
  };

  const handleSeek = (nextSec: number) => {
    const v = videoRef.current;
    if (!v) return;
    v.currentTime = Math.max(0, Math.min(duration || 0, nextSec));
    setCurrentTime(v.currentTime);
    if (partyState) {
      void api.POST("/watch-party/{code}/state", {
        params: { path: { code: partyState.code } },
        body: {
          isPlaying: !v.paused,
          positionSeconds: v.currentTime,
          playbackRate: speed,
        },
      });
    }
  };

  const handleFullscreen = () => {
    if (!containerRef.current) return;
    if (document.fullscreenElement) {
      void document.exitFullscreen();
    } else {
      void containerRef.current.requestFullscreen();
    }
  };

  const handleCreateParty = async () => {
    const { data, error } = await api.POST("/watch-party", {
      body: { mediaItemId: player.media.id, episodeId: player.episode?.id },
    });
    if (error || !data) {
      toast.error(extractErrorMessage(error, "Failed to create Watch Party"));
      return;
    }
    setPartyState(data);
    toast.success(`Watch Party created: ${data.code}`);
  };

  const handleJoinParty = async () => {
    if (!joinCode.trim()) return;
    const { data, error } = await api.POST("/watch-party/{code}/join", {
      params: { path: { code: joinCode.trim().toUpperCase() } },
    });
    if (error || !data) {
      toast.error(extractErrorMessage(error, "Could not join Watch Party"));
      return;
    }
    setPartyState(data);
    handleSeek(data.positionSeconds);
    toast.success(`Joined Watch Party ${data.code}`);
  };

  const mediaProps = {
    ref: videoRef,
    src: streamUrl,
    autoPlay: true,
    playsInline: true,
    crossOrigin: "anonymous" as const,
    className: "w-full h-full object-contain bg-black",
    onLoadedMetadata: (e: React.SyntheticEvent<HTMLVideoElement>) => {
      const el = e.currentTarget;
      setDuration(el.duration || 0);
      if (player.startPositionSeconds && player.startPositionSeconds > 0) {
        el.currentTime = player.startPositionSeconds;
      }
    },
    onTimeUpdate: (e: React.SyntheticEvent<HTMLVideoElement>) => {
      setCurrentTime(e.currentTarget.currentTime);
    },
    onPlay: () => setPaused(false),
    onPause: () => setPaused(true),
  };

  return (
    <div
      ref={containerRef}
      data-testid="aether-player-overlay"
      className="fixed inset-0 z-50 bg-black text-white flex flex-col justify-between overflow-hidden select-none"
      onMouseMove={bumpHud}
    >
      {/* Scoped WebVTT subtitle styling from subtitleSettings */}
      <style>{`[data-testid="aether-player-overlay"] video::cue { font-size: ${subtitleSettings.size}px; background-color: rgba(0, 0, 0, ${(subtitleSettings.bgOpacity / 100).toFixed(2)}); color: #ffffff; }`}</style>

      {/* Video.js 10 Player Surface */}
      <div
        onClick={() => setShowHud((h) => !h)}
        className="absolute inset-0 flex items-center justify-center bg-black cursor-pointer"
      >
        <VideoPlayer>
          {isHLS ? (
            <HlsJsVideo {...mediaProps}>
              {selectedSubUrl && !isAssSub && (
                <track
                  kind="subtitles"
                  src={withStreamAuth(selectedSubUrl)}
                  default
                  label="Subtitle"
                />
              )}
            </HlsJsVideo>
          ) : (
            <Video {...mediaProps}>
              {selectedSubUrl && !isAssSub && (
                <track
                  kind="subtitles"
                  src={withStreamAuth(selectedSubUrl)}
                  default
                  label="Subtitle"
                />
              )}
            </Video>
          )}
        </VideoPlayer>
      </div>

      {/* Live Stats for Nerds Overlay */}
      {showStats && (
        <div className="absolute top-20 left-6 z-30 p-4 rounded-2xl bg-black/85 backdrop-blur-2xl border border-white/[0.14] font-mono text-[11px] space-y-1.5 text-emerald-300 shadow-2xl">
          <div className="text-white/50 text-[10px] uppercase tracking-wider mb-1">
            AETHER TELEMETRY · STATS FOR NERDS
          </div>
          <div>
            Stream: {player.stream.title} ({player.stream.providerName})
          </div>
          <div>
            Video: {player.stream.resolution || "—"} ·{" "}
            {player.stream.videoCodec || "—"} ·{" "}
            {player.stream.hdrFormat || "SDR"}
          </div>
          <div>
            Audio: {player.stream.audioCodec || "—"} · Mode:{" "}
            {player.stream.playbackMode}
          </div>
          <div>
            Bitrate: {formatBitrate(player.stream.bitrate)} · Container:{" "}
            {player.stream.container || "—"}
          </div>
          <div>
            Position: {formatClock(currentTime)} / {formatClock(duration)} ·
            Rate: {speed}x
          </div>
        </div>
      )}

      {/* Skip Intro / Credits Pill */}
      {activeSkipSegment && (
        <button
          type="button"
          onClick={() => handleSeek(activeSkipSegment.endSeconds)}
          style={{ backgroundColor: accent }}
          className="absolute bottom-36 right-8 z-30 px-5 py-2.5 rounded-full text-black font-bold text-xs shadow-2xl hover:scale-105 transition-transform cursor-pointer"
        >
          Skip{" "}
          {activeSkipSegment.kind === "intro"
            ? "Intro"
            : activeSkipSegment.kind === "recap"
              ? "Recap"
              : "Credits"}{" "}
          →
        </button>
      )}

      {/* Top Glass HUD */}
      <div
        className={`relative z-30 p-5 sm:p-7 flex items-center justify-between gap-3 bg-gradient-to-b from-black/90 to-transparent transition-opacity duration-300 ${
          showHud ? "opacity-100" : "opacity-0 pointer-events-none"
        }`}
      >
        <div className="flex items-center gap-3 min-w-0">
          <button
            type="button"
            onClick={handleClose}
            aria-label="Close player"
            className="p-2.5 rounded-full bg-[#0E0E11]/85 backdrop-blur-2xl border border-white/[0.14] hover:border-white/40 cursor-pointer"
          >
            <ArrowLeft className="w-4 h-4" />
          </button>
          <div className="min-w-0">
            <div className="text-sm sm:text-base font-bold truncate">
              {player.media.title}
            </div>
            <div className="font-mono text-[10px] text-white/60 truncate">
              {player.episode
                ? `S${player.episode.seasonNumber} · E${player.episode.episodeNumber} — ${player.episode.title}`
                : `${player.media.releaseYear ?? ""}`}{" "}
              · {player.stream.providerName}
            </div>
          </div>
        </div>
        <div className="flex items-center gap-2 shrink-0">
          <button
            type="button"
            onClick={() => setShowStats((s) => !s)}
            className={`px-3 py-1.5 rounded-full font-mono text-[10px] border transition-all cursor-pointer ${
              showStats
                ? "bg-emerald-500/20 border-emerald-400 text-emerald-300"
                : "bg-[#0E0E11]/85 border-white/[0.14] text-white/75 hover:border-white/35"
            }`}
          >
            Stats for Nerds
          </button>
          {player.stream.resolution && (
            <span className="hidden sm:inline px-3 py-1.5 rounded-full bg-[#0E0E11]/85 border border-white/[0.14] font-mono text-[10px] text-amber-300">
              {player.stream.resolution}
              {player.stream.hdrFormat ? ` · ${player.stream.hdrFormat}` : ""}
            </span>
          )}
        </div>
      </div>

      {/* Bottom Silky Glass HUD */}
      <div
        className={`relative z-30 px-5 sm:px-8 pb-6 pt-10 bg-gradient-to-t from-black via-black/80 to-transparent transition-opacity duration-300 ${
          showHud ? "opacity-100" : "opacity-0 pointer-events-none"
        }`}
      >
        <div className="max-w-5xl mx-auto p-4 rounded-3xl bg-[#0E0E11]/80 backdrop-blur-2xl border border-white/[0.12] border-t-white/[0.2] space-y-3 shadow-2xl">
          {/* Chapter-Marked Timeline Scrubber */}
          <div className="flex items-center gap-3">
            <span className="font-mono text-[11px] text-white/70 w-16">
              {formatClock(currentTime)}
            </span>
            <div className="relative flex-1 flex items-center">
              <input
                type="range"
                min={0}
                max={duration || 100}
                step={0.5}
                value={currentTime}
                onChange={(e) => handleSeek(Number(e.target.value))}
                style={{ accentColor: accent }}
                aria-label="Seek timeline"
                className="w-full cursor-pointer"
              />
              {duration > 0 &&
                segments.map((seg) => (
                  <span
                    key={seg.id}
                    style={{
                      left: `${Math.min(100, (seg.startSeconds / duration) * 100)}%`,
                    }}
                    title={seg.title || seg.kind}
                    className="absolute w-1 h-2.5 bg-white/50 rounded-full pointer-events-none"
                  />
                ))}
            </div>
            <span className="font-mono text-[11px] text-white/50 w-16 text-right">
              {formatClock(duration)}
            </span>
          </div>

          {/* Playback Controls + Popovers */}
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => handleSeek(currentTime - 10)}
                className="p-2 rounded-full hover:bg-white/10 text-white/80 cursor-pointer"
                title="-10s"
              >
                <ArrowRotateLeft className="w-4 h-4" />
              </button>
              <button
                type="button"
                onClick={handleTogglePlay}
                style={{ backgroundColor: accent }}
                aria-label={paused ? "Play" : "Pause"}
                className="w-10 h-10 rounded-full text-black flex items-center justify-center hover:scale-105 transition-transform cursor-pointer"
              >
                {paused ? (
                  <PlayFill className="w-4 h-4 ml-0.5" />
                ) : (
                  <PauseFill className="w-4 h-4" />
                )}
              </button>
              <button
                type="button"
                onClick={() => handleSeek(currentTime + 10)}
                className="p-2 rounded-full hover:bg-white/10 text-white/80 cursor-pointer"
                title="+10s"
              >
                <ArrowRotateRight className="w-4 h-4" />
              </button>
              <button
                type="button"
                onClick={() => {
                  const v = videoRef.current;
                  if (v) {
                    v.muted = !v.muted;
                    setMuted(v.muted);
                  }
                }}
                className="p-2 rounded-full hover:bg-white/10 text-white/75 cursor-pointer"
                aria-label={muted ? "Unmute" : "Mute"}
              >
                {muted ? (
                  <VolumeOff className="w-4 h-4" />
                ) : (
                  <Volume className="w-4 h-4" />
                )}
              </button>
            </div>

            <div className="flex items-center gap-2 relative">
              <button
                type="button"
                onClick={() => setPopover(popover === "party" ? null : "party")}
                className={`px-2.5 py-1.5 rounded-xl font-mono text-[11px] flex items-center gap-1.5 cursor-pointer ${
                  partyState
                    ? "bg-emerald-500/20 border border-emerald-400/40 text-emerald-300"
                    : "bg-white/[0.08] hover:bg-white/15"
                }`}
              >
                <Persons className="w-3.5 h-3.5" />{" "}
                {partyState ? partyState.code : "Party"}
              </button>

              <button
                type="button"
                onClick={() => setPopover(popover === "speed" ? null : "speed")}
                className="px-2.5 py-1.5 rounded-xl bg-white/[0.08] hover:bg-white/15 font-mono text-[11px] cursor-pointer"
              >
                {speed.toFixed(2).replace(/\.00$/, ".0")}x
              </button>

              <button
                type="button"
                onClick={() =>
                  setPopover(popover === "stream" ? null : "stream")
                }
                className="px-3 py-1.5 rounded-xl bg-white/[0.08] hover:bg-white/15 font-mono text-[11px] flex items-center gap-1.5 cursor-pointer"
              >
                <Sliders className="w-3.5 h-3.5" />{" "}
                {player.stream.resolution || "Stream"}
              </button>

              <button
                type="button"
                onClick={() => setPopover(popover === "audio" ? null : "audio")}
                className="p-2 rounded-xl bg-white/[0.08] hover:bg-white/15 cursor-pointer"
                title="Subtitles"
              >
                <FileText className="w-4 h-4" />
              </button>

              <button
                type="button"
                onClick={handleFullscreen}
                className="p-2 rounded-xl bg-white/[0.08] hover:bg-white/15 cursor-pointer"
                title="Fullscreen"
              >
                <ArrowsExpand className="w-4 h-4" />
              </button>

              {/* Popover: Subtitles */}
              {popover === "audio" && (
                <div className="absolute bottom-14 right-0 w-64 p-4 rounded-2xl bg-[#09090B]/95 backdrop-blur-2xl border border-white/[0.15] space-y-2 shadow-2xl">
                  <div className="font-mono text-[10px] uppercase text-white/45">
                    Subtitles
                  </div>
                  <button
                    type="button"
                    onClick={() => {
                      setSelectedSubUrl("");
                      setPopover(null);
                    }}
                    className={`w-full text-left px-2.5 py-1.5 rounded-lg text-xs cursor-pointer ${
                      !selectedSubUrl
                        ? "bg-white text-black font-semibold"
                        : "text-white/75 hover:bg-white/10"
                    }`}
                  >
                    Off
                  </button>
                  {subtitleTracks.map((sub) => (
                    <button
                      key={sub.index}
                      type="button"
                      onClick={() => {
                        setSelectedSubUrl(sub.url || "");
                        setPopover(null);
                      }}
                      className={`w-full text-left px-2.5 py-1.5 rounded-lg text-xs cursor-pointer ${
                        selectedSubUrl === sub.url
                          ? "bg-white text-black font-semibold"
                          : "text-white/75 hover:bg-white/10"
                      }`}
                    >
                      {sub.title || sub.language || `Track ${sub.index}`} (
                      {sub.codec})
                    </button>
                  ))}
                  <div className="font-mono text-[10px] text-white/40 pt-1">
                    Font: {subtitleSettings.size}px · BG:{" "}
                    {subtitleSettings.bgOpacity}%
                  </div>
                </div>
              )}

              {/* Popover: Stream Switcher */}
              {popover === "stream" && (
                <div className="absolute bottom-14 right-0 w-72 p-4 rounded-2xl bg-[#09090B]/95 backdrop-blur-2xl border border-white/[0.15] space-y-2 shadow-2xl max-h-72 overflow-y-auto">
                  <div className="font-mono text-[10px] uppercase text-white/45">
                    Switch Stream Source
                  </div>
                  {player.allStreams.map((st: StreamSource) => (
                    <button
                      key={st.id}
                      type="button"
                      onClick={() => {
                        switchPlayerStream(st);
                        setPopover(null);
                      }}
                      className={`w-full text-left p-2.5 rounded-xl border text-xs cursor-pointer ${
                        player.stream.id === st.id
                          ? "bg-white/10 border-white"
                          : "bg-black border-white/10 hover:border-white/30"
                      }`}
                    >
                      <div className="font-semibold truncate">{st.title}</div>
                      <div className="font-mono text-[10px] text-white/55">
                        {st.resolution || "Auto"} · {formatBitrate(st.bitrate)}{" "}
                        · {st.videoCodec || st.playbackMode}
                      </div>
                    </button>
                  ))}
                </div>
              )}

              {/* Popover: Playback Speed */}
              {popover === "speed" && (
                <div className="absolute bottom-14 right-0 w-36 p-2 rounded-2xl bg-[#09090B]/95 backdrop-blur-2xl border border-white/[0.15] space-y-1 shadow-2xl">
                  {[0.75, 1, 1.25, 1.5, 2].map((sp) => (
                    <button
                      key={sp}
                      type="button"
                      onClick={() => {
                        setSpeed(sp);
                        if (videoRef.current)
                          videoRef.current.playbackRate = sp;
                        setPopover(null);
                      }}
                      className={`w-full text-left px-3 py-1.5 rounded-lg font-mono text-xs cursor-pointer ${
                        speed === sp
                          ? "bg-white text-black font-bold"
                          : "text-white/75 hover:bg-white/10"
                      }`}
                    >
                      {sp.toFixed(2).replace(/\.00$/, ".0")}x
                    </button>
                  ))}
                </div>
              )}

              {/* Popover: Watch Party */}
              {popover === "party" && (
                <div className="absolute bottom-14 right-0 w-72 p-4 rounded-2xl bg-[#09090B]/95 backdrop-blur-2xl border border-white/[0.15] space-y-3 shadow-2xl">
                  <div className="font-mono text-[10px] uppercase text-white/45">
                    Watch Party Sync
                  </div>
                  {partyState ? (
                    <div className="space-y-2 text-xs">
                      <div className="font-mono text-emerald-400 font-bold">
                        Room Code: {partyState.code}
                      </div>
                      <div className="text-white/55">
                        {partyState.participants.length} participant(s)
                        connected
                      </div>
                      <button
                        type="button"
                        onClick={async () => {
                          await api.DELETE("/watch-party/{code}/leave", {
                            params: { path: { code: partyState.code } },
                          });
                          setPartyState(null);
                          setPopover(null);
                        }}
                        className="w-full py-1.5 rounded-xl bg-rose-500/15 border border-rose-500/30 text-rose-300 text-xs font-semibold cursor-pointer"
                      >
                        Leave Party
                      </button>
                    </div>
                  ) : (
                    <div className="space-y-2">
                      <button
                        type="button"
                        onClick={handleCreateParty}
                        style={{ backgroundColor: accent }}
                        className="w-full py-2 rounded-xl text-black font-bold text-xs cursor-pointer"
                      >
                        Start Watch Party
                      </button>
                      <div className="flex gap-1.5">
                        <input
                          value={joinCode}
                          onChange={(e) => setJoinCode(e.target.value)}
                          placeholder="Room code"
                          className="flex-1 bg-black border border-white/[0.14] rounded-xl px-2.5 py-1.5 font-mono text-xs text-white uppercase"
                        />
                        <button
                          type="button"
                          onClick={handleJoinParty}
                          className="px-3 py-1.5 rounded-xl bg-white/15 text-xs font-semibold cursor-pointer"
                        >
                          Join
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
