import {
  type CSSProperties,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Video, VideoPlayer } from "@videojs/react/video";
import { HlsJsVideo } from "@videojs/react/media/hlsjs-video";
import {
  ArrowLeft,
  ArrowRotateLeft,
  ArrowRotateRight,
  ArrowsExpand,
  PauseFill,
  PlayFill,
  Volume,
  VolumeOff,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import {
  api,
  extractErrorMessage,
  withStreamAuth,
  type MediaSegment,
  type WatchPartyState,
} from "@/api/client";
import { cn } from "@/lib/cn";
import {
  appStore,
  closePlayer,
  subscribeWatchParty,
  switchPlayerStream,
  type PlayerLaunchState,
} from "@/state/store";
import {
  Badge,
  Button,
  Surface,
  Tooltip,
  TooltipProvider,
} from "@/components/ui/primitives";
import { PlayerPopovers, type PlayerPopoverKind } from "./PlayerPopovers";
import { PlayerStatsOverlay } from "./PlayerStatsOverlay";
import { PlayerTimeline } from "./PlayerTimeline";

function ActivePlayerSession({ player }: { player: PlayerLaunchState }) {
  const subtitleSettings = useStore(appStore, (s) => s.subtitleSettings);
  const activeProfile = useStore(appStore, (s) => s.activeProfile);
  const queryClient = useQueryClient();

  const containerRef = useRef<HTMLDivElement>(null);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const hideHudTimer = useRef<number | null>(null);
  const autoSkippedRef = useRef<Set<string>>(new Set());
  const remuxRetriedRef = useRef<Set<string>>(new Set());

  const [paused, setPaused] = useState(false);
  const [muted, setMuted] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [speed, setSpeed] = useState(1);
  const [showHud, setShowHud] = useState(true);
  const [popover, setPopover] = useState<PlayerPopoverKind>(null);
  const [showStats, setShowStats] = useState(false);
  const [selectedSubUrl, setSelectedSubUrl] = useState("");
  const [selectedAudioIndex, setSelectedAudioIndex] = useState(0);
  const [remuxSeekOffset, setRemuxSeekOffset] = useState(() =>
    player.stream.playbackMode === "remux" &&
    player.stream.remuxUrl &&
    player.startPositionSeconds &&
    player.startPositionSeconds > 1
      ? Math.floor(player.startPositionSeconds)
      : 0,
  );
  const [partyState, setPartyState] = useState<WatchPartyState | null>(null);
  const [joinCode, setJoinCode] = useState("");

  useEffect(() => {
    return () => {
      if (hideHudTimer.current !== null) {
        window.clearTimeout(hideHudTimer.current);
      }
    };
  }, []);

  const { data: segmentsRes } = useQuery({
    queryKey: ["segments", player.media.id, player.episode?.id],
    queryFn: async () => {
      const { data } = await api.GET("/media/{mediaId}/segments", {
        params: {
          path: { mediaId: player.media.id },
          query: player.episode ? { episodeId: player.episode.id } : undefined,
        },
      });
      return data?.items ?? [];
    },
  });

  const { data: playbackInfo } = useQuery({
    queryKey: ["playback-info", player.media.id, player.episode?.id],
    queryFn: async () => {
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
  });

  const { data: mediaSubtitles } = useQuery({
    queryKey: ["media-subtitles", player.media.id, player.episode?.id],
    queryFn: async () => {
      const { data } = await api.GET("/media/{mediaId}/subtitles", {
        params: {
          path: { mediaId: player.media.id },
          query: player.episode ? { episodeId: player.episode.id } : undefined,
        },
      });
      return data?.items ?? [];
    },
  });

  const segments: MediaSegment[] = useMemo(
    () => segmentsRes ?? playbackInfo?.segments ?? [],
    [segmentsRes, playbackInfo?.segments],
  );
  const audioTracks = playbackInfo?.recommended?.audioTracks ?? [];
  const subtitleTracks = useMemo(() => {
    const merged = [
      ...(playbackInfo?.recommended?.subtitleTracks ?? []),
      ...(mediaSubtitles ?? []),
    ];
    const seenUrls = new Set<string>();
    return merged.filter((track) => {
      if (!track.url) return true;
      if (seenUrls.has(track.url)) return false;
      seenUrls.add(track.url);
      return true;
    });
  }, [playbackInfo?.recommended?.subtitleTracks, mediaSubtitles]);

  const selectedSubTrack = subtitleTracks.find((t) => t.url === selectedSubUrl);
  const isAssSub =
    !!selectedSubUrl &&
    (/ass|ssa/i.test(selectedSubTrack?.codec ?? "") ||
      /\.(ass|ssa)(\?|$)/i.test(selectedSubUrl));

  // Dynamically mount JASSUB for ASS/SSA anime subtitle rendering
  useEffect(() => {
    if (!isAssSub || !selectedSubUrl) return undefined;
    const videoEl = videoRef.current;
    if (!videoEl) return undefined;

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
  }, [isAssSub, selectedSubUrl]);

  const activePartyCode = partyState?.code ?? null;

  // Listen for typed Watch Party pub-sub events
  useEffect(() => {
    if (!activePartyCode) return undefined;
    return subscribeWatchParty((detail) => {
      if (detail.payload.code !== activePartyCode) return;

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
    });
  }, [activePartyCode]);

  const syncProgress = useCallback(
    async (pos: number, dur: number, completed = false) => {
      if (dur <= 0) return;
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
      void queryClient.invalidateQueries({ queryKey: ["playback"] });
    },
    [player.media.id, player.episode?.id, queryClient],
  );

  const isRemux =
    Boolean(player.stream.remuxUrl) &&
    (player.stream.playbackMode === "remux" || selectedAudioIndex > 0);

  const activePlaybackUrl = useMemo(() => {
    if (isRemux && player.stream.remuxUrl) {
      const params: string[] = [];
      if (selectedAudioIndex > 0) {
        params.push(`audio=${selectedAudioIndex}`);
      }
      if (remuxSeekOffset > 0) {
        params.push(`start=${Math.floor(remuxSeekOffset)}`);
      }
      if (params.length === 0) return player.stream.remuxUrl;
      const sep = player.stream.remuxUrl.includes("?") ? "&" : "?";
      return `${player.stream.remuxUrl}${sep}${params.join("&")}`;
    }
    return player.stream.url;
  }, [
    isRemux,
    player.stream.remuxUrl,
    player.stream.url,
    selectedAudioIndex,
    remuxSeekOffset,
  ]);

  const knownRuntime =
    player.episode?.runtimeSeconds || player.media.runtimeSeconds || 0;
  const effectiveDuration =
    duration > 0 && Number.isFinite(duration)
      ? isRemux
        ? Math.max(knownRuntime, remuxSeekOffset + duration)
        : duration
      : knownRuntime;
  const effectiveCurrentTime = (isRemux ? remuxSeekOffset : 0) + currentTime;

  const streamUrl = withStreamAuth(activePlaybackUrl);
  const isHLS =
    !isRemux &&
    (player.stream.playbackMode === "hls" ||
      activePlaybackUrl.toLowerCase().includes(".m3u8"));

  // Heartbeat progress every 10s
  useEffect(() => {
    const id = window.setInterval(() => {
      const v = videoRef.current;
      if (v && !v.paused && effectiveDuration > 0) {
        const cur = (isRemux ? remuxSeekOffset : 0) + v.currentTime;
        void syncProgress(
          cur,
          effectiveDuration,
          cur / effectiveDuration > 0.92,
        );
      }
    }, 10_000);
    return () => window.clearInterval(id);
  }, [syncProgress, effectiveDuration, isRemux, remuxSeekOffset]);

  // Escape & keyboard shortcuts (respect inputs & open popovers)
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const isFormEl =
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable);

      if (e.key === "Escape") {
        if (popover !== null) return;
        const v = videoRef.current;
        if (v && v.duration > 0) void syncProgress(v.currentTime, v.duration);
        closePlayer();
      } else if (isFormEl) {
        return;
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
  }, [popover, syncProgress]);

  const bumpHud = useCallback(() => {
    setShowHud(true);
    if (hideHudTimer.current !== null) {
      window.clearTimeout(hideHudTimer.current);
    }
    hideHudTimer.current = window.setTimeout(() => {
      if (!paused && popover === null) setShowHud(false);
    }, 3500);
  }, [paused, popover]);

  // Auto-skip intro/credits when enabled in active profile preferences
  useEffect(() => {
    const seg = segments.find(
      (s) =>
        (s.kind === "intro" || s.kind === "credits") &&
        effectiveCurrentTime >= s.startSeconds &&
        effectiveCurrentTime < s.endSeconds - 1,
    );
    if (!seg || autoSkippedRef.current.has(seg.id)) return;

    const shouldSkip =
      (seg.kind === "intro" && activeProfile?.preferences?.autoSkipIntro) ||
      (seg.kind === "credits" && activeProfile?.preferences?.autoSkipCredits);
    if (!shouldSkip) return;

    const v = videoRef.current;
    if (!v) return;
    autoSkippedRef.current.add(seg.id);
    if (isRemux) {
      setRemuxSeekOffset(Math.floor(seg.endSeconds));
      setCurrentTime(0);
    } else {
      v.currentTime = seg.endSeconds;
      setCurrentTime(seg.endSeconds);
    }
    toast(seg.kind === "intro" ? "Auto-skipped intro" : "Auto-skipped credits");
  }, [
    segments,
    effectiveCurrentTime,
    isRemux,
    activeProfile?.preferences?.autoSkipIntro,
    activeProfile?.preferences?.autoSkipCredits,
  ]);

  const activeSkipSegment = segments.find(
    (seg) =>
      (seg.kind === "intro" ||
        seg.kind === "credits" ||
        seg.kind === "recap") &&
      effectiveCurrentTime >= seg.startSeconds &&
      effectiveCurrentTime < seg.endSeconds - 1,
  );

  const hudVisible = showHud || paused || popover !== null;

  const handleClose = () => {
    if (effectiveDuration > 0) {
      void syncProgress(effectiveCurrentTime, effectiveDuration);
    }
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
      if (effectiveDuration > 0) {
        void syncProgress(effectiveCurrentTime, effectiveDuration);
      }
    }
    if (partyState) {
      void api.POST("/watch-party/{code}/state", {
        params: { path: { code: partyState.code } },
        body: {
          isPlaying: willPlay,
          positionSeconds: effectiveCurrentTime,
          playbackRate: speed,
        },
      });
    }
  };

  const handleSeek = (nextSec: number) => {
    const clamped = Math.max(
      0,
      effectiveDuration > 0 ? Math.min(effectiveDuration, nextSec) : nextSec,
    );
    if (isRemux) {
      setRemuxSeekOffset(Math.floor(clamped));
      setCurrentTime(0);
    } else {
      const v = videoRef.current;
      if (!v) return;
      v.currentTime = clamped;
      setCurrentTime(clamped);
    }
    if (partyState) {
      const v = videoRef.current;
      void api.POST("/watch-party/{code}/state", {
        params: { path: { code: partyState.code } },
        body: {
          isPlaying: v ? !v.paused : !paused,
          positionSeconds: clamped,
          playbackRate: speed,
        },
      });
    }
  };

  const handleSelectAudio = (nextIdx: number) => {
    const curPos = Math.floor(effectiveCurrentTime);
    setSelectedAudioIndex(nextIdx);
    if (player.stream.remuxUrl && curPos > 1) {
      setRemuxSeekOffset(curPos);
      setCurrentTime(0);
    }
    if (
      nextIdx > 0 &&
      player.stream.playbackMode !== "remux" &&
      player.stream.remuxUrl
    ) {
      toast("Switching audio track via server remux");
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

  const handleLeaveParty = async () => {
    if (!partyState) return;
    await api.DELETE("/watch-party/{code}/leave", {
      params: { path: { code: partyState.code } },
    });
    setPartyState(null);
    setPopover(null);
  };

  const mediaProps = {
    ref: videoRef,
    src: streamUrl,
    autoPlay: true,
    playsInline: true,
    crossOrigin: "anonymous" as const,
    className: "w-full h-full object-contain bg-canvas",
    onLoadedMetadata: (e: React.SyntheticEvent<HTMLVideoElement>) => {
      const el = e.currentTarget;
      setDuration(el.duration || 0);
      if (
        !isRemux &&
        player.startPositionSeconds &&
        player.startPositionSeconds > 0
      ) {
        el.currentTime = player.startPositionSeconds;
      }
    },
    onTimeUpdate: (e: React.SyntheticEvent<HTMLVideoElement>) => {
      setCurrentTime(e.currentTarget.currentTime);
    },
    onPlay: () => setPaused(false),
    onPause: () => setPaused(true),
    onError: () => {
      if (
        player.stream.remuxUrl &&
        player.stream.playbackMode !== "remux" &&
        !remuxRetriedRef.current.has(player.stream.id)
      ) {
        remuxRetriedRef.current.add(player.stream.id);
        toast("Switching to server remux for browser compatibility");
        switchPlayerStream({
          ...player.stream,
          playbackMode: "remux",
        });
      }
    },
  };

  const cueStyle = {
    "--cue-font-size": `${subtitleSettings.size}px`,
    "--cue-bg": `oklch(0 0 0 / ${(subtitleSettings.bgOpacity / 100).toFixed(2)})`,
  } as CSSProperties;

  return (
    <TooltipProvider delay={450} closeDelay={0} timeout={350}>
      <div
        ref={containerRef}
        data-testid="aether-player-overlay"
        style={cueStyle}
        className="aether-player-overlay fixed inset-0 z-50 bg-canvas text-ink flex flex-col justify-between overflow-hidden select-none"
        onMouseMove={bumpHud}
      >
        {/* Video.js 10 Player Surface */}
        <div
          onClick={() => setShowHud((h) => !h)}
          className="absolute inset-0 flex items-center justify-center bg-canvas cursor-pointer"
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
          <PlayerStatsOverlay
            stream={player.stream}
            currentTime={effectiveCurrentTime}
            duration={effectiveDuration}
            speed={speed}
          />
        )}

        {/* Skip Intro / Credits Pill */}
        {activeSkipSegment && (
          <Button
            variant="accent"
            size="md"
            onClick={() => handleSeek(activeSkipSegment.endSeconds)}
            className="aether-player-chip absolute bottom-36 right-8 z-30 shadow-elevated"
          >
            Skip{" "}
            {activeSkipSegment.kind === "intro"
              ? "Intro"
              : activeSkipSegment.kind === "recap"
                ? "Recap"
                : "Credits"}{" "}
            →
          </Button>
        )}

        {/* Top Glass HUD */}
        <div
          data-hidden={!hudVisible ? "true" : undefined}
          className="aether-player-hud aether-player-hud-top relative z-30 p-5 sm:p-7 flex items-center justify-between gap-3 bg-gradient-to-b from-canvas/90 to-transparent"
        >
          <div className="flex items-center gap-3 min-w-0">
            <Tooltip
              content="Close (Esc)"
              side="bottom"
              container={containerRef}
            >
              <Button
                variant="iconGlass"
                size="iconLg"
                onClick={handleClose}
                aria-label="Close player"
              >
                <ArrowLeft className="w-4 h-4" />
              </Button>
            </Tooltip>
            <div className="min-w-0">
              <div className="text-sm sm:text-base font-bold truncate">
                {player.media.title}
              </div>
              <div className="font-mono tabular-nums text-[10px] text-ink-muted truncate">
                {player.episode
                  ? `S${player.episode.seasonNumber} · E${player.episode.episodeNumber} — ${player.episode.title}`
                  : `${player.media.releaseYear ?? ""}`}{" "}
                · {player.stream.providerName}
              </div>
            </div>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <Button
              variant="glass"
              size="none"
              onClick={() => setShowStats((s) => !s)}
              className={cn(
                "px-3 py-1.5 font-mono text-[10px] font-medium",
                showStats
                  ? "bg-success-soft border-success-border text-success"
                  : "text-ink-secondary",
              )}
            >
              Stats for Nerds
            </Button>
            {player.stream.resolution && (
              <Badge
                tone="neutral"
                shape="pill"
                mono
                className="hidden sm:inline-flex px-3 py-1.5 bg-surface-elevated/85 border-line-strong text-warning"
              >
                {player.stream.resolution}
                {player.stream.hdrFormat ? ` · ${player.stream.hdrFormat}` : ""}
              </Badge>
            )}
          </div>
        </div>

        {/* Bottom Silky Glass HUD */}
        <div
          data-hidden={!hudVisible ? "true" : undefined}
          className="aether-player-hud aether-player-hud-bottom relative z-30 px-5 sm:px-8 pb-6 pt-10 bg-gradient-to-t from-canvas via-canvas/80 to-transparent"
        >
          <Surface
            variant="glass"
            radius="3xl"
            padding="none"
            className="max-w-5xl mx-auto p-4 space-y-3"
          >
            <PlayerTimeline
              currentTime={effectiveCurrentTime}
              duration={effectiveDuration}
              segments={segments}
              onSeek={handleSeek}
            />

            {/* Playback Controls + Base UI Popovers */}
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-2">
                <Tooltip content="Back 10s" container={containerRef}>
                  <Button
                    variant="iconGhost"
                    size="icon"
                    onClick={() => handleSeek(effectiveCurrentTime - 10)}
                    aria-label="Seek back 10 seconds"
                  >
                    <ArrowRotateLeft className="w-4 h-4" />
                  </Button>
                </Tooltip>
                <Tooltip
                  content={paused ? "Play (Space)" : "Pause (Space)"}
                  container={containerRef}
                >
                  <Button
                    variant="accent"
                    size="none"
                    onClick={handleTogglePlay}
                    aria-label={paused ? "Play" : "Pause"}
                    className="w-10 h-10 rounded-full"
                  >
                    {paused ? (
                      <PlayFill className="w-4 h-4 ml-0.5" />
                    ) : (
                      <PauseFill className="w-4 h-4" />
                    )}
                  </Button>
                </Tooltip>
                <Tooltip content="Forward 10s" container={containerRef}>
                  <Button
                    variant="iconGhost"
                    size="icon"
                    onClick={() => handleSeek(effectiveCurrentTime + 10)}
                    aria-label="Seek forward 10 seconds"
                  >
                    <ArrowRotateRight className="w-4 h-4" />
                  </Button>
                </Tooltip>
                <Tooltip
                  content={muted ? "Unmute" : "Mute"}
                  container={containerRef}
                >
                  <Button
                    variant="iconGhost"
                    size="icon"
                    onClick={() => {
                      const v = videoRef.current;
                      if (v) {
                        v.muted = !v.muted;
                        setMuted(v.muted);
                      }
                    }}
                    aria-label={muted ? "Unmute" : "Mute"}
                  >
                    {muted ? (
                      <VolumeOff className="w-4 h-4" />
                    ) : (
                      <Volume className="w-4 h-4" />
                    )}
                  </Button>
                </Tooltip>
              </div>

              <div className="flex items-center gap-2">
                <PlayerPopovers
                  containerRef={containerRef}
                  popover={popover}
                  setPopover={setPopover}
                  partyState={partyState}
                  joinCode={joinCode}
                  setJoinCode={setJoinCode}
                  onCreateParty={() => void handleCreateParty()}
                  onJoinParty={() => void handleJoinParty()}
                  onLeaveParty={() => void handleLeaveParty()}
                  speed={speed}
                  onChangeSpeed={(nextSpeed) => {
                    setSpeed(nextSpeed);
                    if (videoRef.current) {
                      videoRef.current.playbackRate = nextSpeed;
                    }
                  }}
                  activeStream={player.stream}
                  allStreams={player.allStreams}
                  onSwitchStream={(nextStream) => {
                    if (nextStream.playbackMode === "external") {
                      window.open(
                        nextStream.url,
                        "_blank",
                        "noopener,noreferrer",
                      );
                      toast(
                        `Opened external stream from ${nextStream.providerName}`,
                      );
                      return;
                    }
                    if (nextStream.id === player.stream.id) {
                      if (nextStream.playbackMode === "remux") {
                        setRemuxSeekOffset(Math.floor(effectiveCurrentTime));
                        setCurrentTime(0);
                      } else {
                        setRemuxSeekOffset(0);
                      }
                    } else {
                      setSelectedAudioIndex(0);
                      setRemuxSeekOffset(0);
                    }
                    switchPlayerStream(nextStream);
                  }}
                  audioTracks={audioTracks}
                  selectedAudioIndex={selectedAudioIndex}
                  onSelectAudio={handleSelectAudio}
                  subtitleTracks={subtitleTracks}
                  selectedSubUrl={selectedSubUrl}
                  onSelectSubtitle={setSelectedSubUrl}
                  subtitleSettings={subtitleSettings}
                />

                <Tooltip content="Fullscreen" container={containerRef}>
                  <Button
                    variant="iconSubtle"
                    size="none"
                    onClick={handleFullscreen}
                    aria-label="Toggle fullscreen"
                    className="p-2"
                  >
                    <ArrowsExpand className="w-4 h-4" />
                  </Button>
                </Tooltip>
              </div>
            </div>
          </Surface>
        </div>
      </div>
    </TooltipProvider>
  );
}

export function AetherPlayerOverlay() {
  const player = useStore(appStore, (s) => s.player);
  if (!player) return null;
  return (
    <ActivePlayerSession
      key={`${player.media.id}:${player.episode?.id ?? "movie"}`}
      player={player}
    />
  );
}
