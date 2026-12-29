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
import { Container, Gesture, Hotkey } from "@videojs/react";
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
import type { EmbeddedTracks, TracksSnapshot } from "./embedded-tracks";
import { getActiveCue } from "./embedded-tracks/subtitle-text";
import {
  PlayerPopovers,
  type PlayerPopoverKind,
  type SubtitleSelection,
} from "./PlayerPopovers";
import { PlayerStatsOverlay } from "./PlayerStatsOverlay";
import { PlayerTimeline } from "./PlayerTimeline";

type LoadStage = "tracks" | "preparing" | null;

async function probeStreamHttpError(url: string): Promise<string | null> {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), 4000);
  try {
    const resp = await fetch(url, {
      headers: { Range: "bytes=0-0" },
      signal: controller.signal,
    });
    if (resp.status >= 400) {
      const text = (await resp.text().catch(() => "")).trim().slice(0, 220);
      return text || `Stream unavailable (HTTP ${resp.status})`;
    }
    return null;
  } catch {
    return null;
  } finally {
    window.clearTimeout(timer);
  }
}

function ActivePlayerSession({ player }: { player: PlayerLaunchState }) {
  const subtitleSettings = useStore(appStore, (s) => s.subtitleSettings);
  const activeProfile = useStore(appStore, (s) => s.activeProfile);
  const queryClient = useQueryClient();

  const streamUrl = withStreamAuth(player.stream.url);
  const isHLS =
    player.stream.playbackMode === "hls" ||
    player.stream.url.toLowerCase().includes(".m3u8");

  const containerRef = useRef<HTMLDivElement>(null);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const hideHudTimer = useRef<number | null>(null);
  const autoSkippedRef = useRef<Set<string>>(new Set());
  const tracksRef = useRef<EmbeddedTracks | null>(null);
  const preferredAudioLangRef = useRef<string | undefined>(
    activeProfile?.preferences?.preferredAudioLang || undefined,
  );
  const startPositionRef = useRef<number | null>(
    player.startPositionSeconds && player.startPositionSeconds > 0
      ? player.startPositionSeconds
      : null,
  );
  const fallbackResumeRef = useRef<number | null>(null);
  const fallbackTriedRef = useRef(false);
  const activeStreamUrlRef = useRef(streamUrl);

  const [paused, setPaused] = useState(false);
  const [muted, setMuted] = useState(false);
  const [buffering, setBuffering] = useState(false);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const hudHoveredRef = useRef(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [speed, setSpeed] = useState(1);
  const [showHud, setShowHud] = useState(true);
  const [popover, setPopover] = useState<PlayerPopoverKind>(null);
  const [showStats, setShowStats] = useState(false);
  const [selectedSubUrl, setSelectedSubUrl] = useState("");
  const [resolvedSrc, setResolvedSrc] = useState<string | null>(() =>
    isHLS ? streamUrl : null,
  );
  const [isBrowserMse, setIsBrowserMse] = useState(false);
  const [loadStage, setLoadStage] = useState<LoadStage>(() =>
    isHLS ? null : "tracks",
  );
  const [playbackError, setPlaybackError] = useState<string | null>(null);
  const [embeddedSnapshot, setEmbeddedSnapshot] =
    useState<TracksSnapshot | null>(null);
  const [partyState, setPartyState] = useState<WatchPartyState | null>(null);
  const [joinCode, setJoinCode] = useState("");

  useEffect(() => {
    preferredAudioLangRef.current =
      activeProfile?.preferences?.preferredAudioLang || undefined;
  }, [activeProfile?.preferences?.preferredAudioLang]);

  useEffect(() => {
    return () => {
      if (hideHudTimer.current !== null) {
        window.clearTimeout(hideHudTimer.current);
      }
    };
  }, []);

  // Inspect Matroska/WebM container tracks directly in-browser over HTTP Range requests.
  useEffect(() => {
    activeStreamUrlRef.current = streamUrl;
    if (isHLS) {
      tracksRef.current = null;
      setEmbeddedSnapshot(null);
      setIsBrowserMse(false);
      setLoadStage(null);
      setPlaybackError(null);
      setResolvedSrc(streamUrl);
      return undefined;
    }

    const abort = new AbortController();
    let disposed = false;
    let instance: EmbeddedTracks | null = null;
    let unsubSnapshot: (() => void) | null = null;
    let unsubFallback: (() => void) | null = null;

    fallbackTriedRef.current = false;
    setEmbeddedSnapshot(null);
    setSelectedSubUrl("");
    setIsBrowserMse(false);
    setPlaybackError(null);
    setLoadStage("tracks");
    setResolvedSrc(null);

    void import("./embedded-tracks")
      .then(async ({ createEmbeddedTracks }) => {
        if (disposed || abort.signal.aborted) return;
        const tracks = createEmbeddedTracks({
          url: streamUrl,
          locale: navigator.language || "en",
          trackName: (number) => `Track ${number}`,
          preferredAudioLanguage: preferredAudioLangRef.current,
          onStage: (stage) => {
            if (!disposed && !abort.signal.aborted) setLoadStage(stage);
          },
        });
        instance = tracks;
        tracksRef.current = tracks;
        unsubSnapshot = tracks.subscribe(() => {
          if (!disposed && !abort.signal.aborted) {
            setEmbeddedSnapshot(tracks.getSnapshot());
          }
        });
        unsubFallback = tracks.onFallback((fallbackSource) => {
          if (disposed || abort.signal.aborted) return;
          fallbackResumeRef.current = tracks.takeResumeTime() ?? null;
          setIsBrowserMse(false);
          setResolvedSrc(fallbackSource.src);
          toast("Switched to direct stream playback");
        });

        const source = await tracks.load(abort.signal);
        if (disposed || abort.signal.aborted) return;
        if (source.error) {
          setLoadStage(null);
          setPlaybackError(source.error);
          toast.error(source.error);
          return;
        }
        const snapshot = tracks.getSnapshot();
        setEmbeddedSnapshot(snapshot);
        if (snapshot.audioWarning) {
          toast.warning(snapshot.audioWarning);
        }
        // Bind video listeners BEFORE assigning video.src so MSE sourceopen sees the element.
        tracks.attachVideo(videoRef.current);
        setIsBrowserMse(source.src !== streamUrl);
        setResolvedSrc(source.src);
      })
      .catch(() => {
        if (disposed || abort.signal.aborted) return;
        setIsBrowserMse(false);
        setLoadStage(null);
        setResolvedSrc(streamUrl);
      });

    return () => {
      disposed = true;
      abort.abort();
      unsubSnapshot?.();
      unsubFallback?.();
      instance?.dispose();
      if (tracksRef.current === instance) {
        tracksRef.current = null;
      }
    };
  }, [streamUrl, isHLS]);

  // Ensure the video element stays attached and starts playback once resolvedSrc is ready.
  useEffect(() => {
    if (!resolvedSrc) return;
    const videoEl = videoRef.current;
    if (!videoEl) return;
    tracksRef.current?.attachVideo(videoEl);
    void videoEl.play().catch(() => undefined);
  }, [resolvedSrc]);

  const playerMediaId = player.media.externalIds?.tmdb
    ? `tmdb:${player.media.kind}:${player.media.externalIds.tmdb}`
    : player.media.id;

  const { data: segmentsRes } = useQuery({
    queryKey: ["segments", playerMediaId, player.episode?.id],
    queryFn: async () => {
      const { data } = await api.GET("/media/{mediaId}/segments", {
        params: {
          path: { mediaId: playerMediaId },
          query: player.episode ? { episodeId: player.episode.id } : undefined,
        },
      });
      return data?.items ?? [];
    },
  });

  const { data: playbackInfo } = useQuery({
    queryKey: ["playback-info", playerMediaId, player.episode?.id],
    queryFn: async () => {
      const { data } = await api.POST("/media/{mediaId}/playback-info", {
        params: { path: { mediaId: playerMediaId } },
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
    queryKey: ["media-subtitles", playerMediaId, player.episode?.id],
    queryFn: async () => {
      const { data } = await api.GET("/media/{mediaId}/subtitles", {
        params: {
          path: { mediaId: playerMediaId },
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

  const embeddedAudio = embeddedSnapshot?.audio ?? [];
  const embeddedSubtitles = embeddedSnapshot?.subtitles ?? [];
  const activeEmbeddedSub = embeddedSnapshot?.activeSubtitle;
  const embeddedSubtitleStatus = embeddedSnapshot?.subtitleStatus ?? "idle";

  const activeEmbeddedCue = useMemo(() => {
    if (!embeddedSnapshot || embeddedSnapshot.activeSubtitle === undefined) {
      return null;
    }
    return getActiveCue(embeddedSnapshot.cues, currentTime);
  }, [embeddedSnapshot, currentTime]);

  const browserAudioLabel = useMemo(() => {
    const activeTrack = embeddedSnapshot?.audio.find(
      (track) => track.id === embeddedSnapshot.activeAudio,
    );
    if (activeTrack) {
      if (activeTrack.mode === "transcode") {
        const target =
          activeTrack.transcodeCodec === "flac"
            ? "Browser FLAC"
            : "Browser Opus";
        return `${activeTrack.label} · ${activeTrack.detail} (${target})`;
      }
      return `${activeTrack.label} · ${activeTrack.detail} (Browser MSE)`;
    }
    if (embeddedSnapshot?.audioWarning) {
      return embeddedSnapshot.audioWarning;
    }
    if (isBrowserMse) return "Direct Play · Browser Audio";
    return undefined;
  }, [
    embeddedSnapshot?.audio,
    embeddedSnapshot?.activeAudio,
    embeddedSnapshot?.audioWarning,
    isBrowserMse,
  ]);

  const selectedSubTrack = subtitleTracks.find((t) => t.url === selectedSubUrl);
  const isAssSub =
    activeEmbeddedSub === undefined &&
    !!selectedSubUrl &&
    (/ass|ssa/i.test(selectedSubTrack?.codec ?? "") ||
      /\.(ass|ssa)(\?|$)/i.test(selectedSubUrl));

  // Dynamically mount JASSUB for external ASS/SSA subtitle rendering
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
          mediaItemId: playerMediaId,
          episodeId: player.episode?.id,
          positionSeconds: pos,
          durationSeconds: dur,
          completed,
        },
      });
      void queryClient.invalidateQueries({ queryKey: ["get", "/home"] });
      void queryClient.invalidateQueries({ queryKey: ["home"] });
      void queryClient.invalidateQueries({ queryKey: ["playback"] });
    },
    [playerMediaId, player.episode?.id, queryClient],
  );

  const knownRuntime =
    player.episode?.runtimeSeconds || player.media.runtimeSeconds || 0;
  const effectiveDuration =
    duration > 0 && Number.isFinite(duration) ? duration : knownRuntime;
  const effectiveCurrentTime = currentTime;

  // Heartbeat progress every 10s
  useEffect(() => {
    const id = window.setInterval(() => {
      const v = videoRef.current;
      if (v && !v.paused && effectiveDuration > 0) {
        void syncProgress(
          v.currentTime,
          effectiveDuration,
          v.currentTime / effectiveDuration > 0.92,
        );
      }
    }, 10_000);
    return () => window.clearInterval(id);
  }, [syncProgress, effectiveDuration]);

  // Sync fullscreen state across F hotkey, double-click, button, and Esc
  useEffect(() => {
    const onFsChange = () => {
      setIsFullscreen(Boolean(document.fullscreenElement));
    };
    document.addEventListener("fullscreenchange", onFsChange);
    return () => document.removeEventListener("fullscreenchange", onFsChange);
  }, []);

  // Escape closes the player overlay (when not in fullscreen and no popover is open);
  // all playback hotkeys (Space/K/J/L/M/F/C/I/Arrows) are handled natively by Video.js 10 <Hotkey>.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || popover !== null || document.fullscreenElement) {
        return;
      }
      e.preventDefault();
      const v = videoRef.current;
      if (v && v.duration > 0) void syncProgress(v.currentTime, v.duration);
      closePlayer();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [popover, syncProgress]);

  const scheduleHudHide = useCallback(() => {
    if (hideHudTimer.current !== null) {
      window.clearTimeout(hideHudTimer.current);
      hideHudTimer.current = null;
    }
    if (!paused && popover === null && !hudHoveredRef.current) {
      hideHudTimer.current = window.setTimeout(() => {
        if (!hudHoveredRef.current) {
          setShowHud(false);
        }
      }, 3000);
    }
  }, [paused, popover]);

  const bumpHud = useCallback(() => {
    setShowHud(true);
    scheduleHudHide();
  }, [scheduleHudHide]);

  // Auto-hide HUD after 3s whenever playback starts or popover closes
  useEffect(() => {
    if (paused || popover !== null) {
      if (hideHudTimer.current !== null) {
        window.clearTimeout(hideHudTimer.current);
        hideHudTimer.current = null;
      }
      return;
    }
    scheduleHudHide();
  }, [paused, popover, showHud, scheduleHudHide]);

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
    v.currentTime = seg.endSeconds;
    setCurrentTime(seg.endSeconds);
    toast(seg.kind === "intro" ? "Auto-skipped intro" : "Auto-skipped credits");
  }, [
    segments,
    effectiveCurrentTime,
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
    if (document.fullscreenElement) {
      void document.exitFullscreen().catch(() => undefined);
    }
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
    const v = videoRef.current;
    if (!v) return;
    v.currentTime = clamped;
    setCurrentTime(clamped);
    tracksRef.current?.setPlayhead(clamped);
    if (partyState) {
      void api.POST("/watch-party/{code}/state", {
        params: { path: { code: partyState.code } },
        body: {
          isPlaying: !v.paused,
          positionSeconds: clamped,
          playbackRate: speed,
        },
      });
    }
  };

  const handleSelectEmbeddedAudio = (id: number) => {
    void tracksRef.current?.selectAudio(id).then((ok) => {
      if (!ok) {
        toast.error("Could not switch to that audio track");
      }
    });
  };

  const handleSelectSubtitle = (selection: SubtitleSelection) => {
    if (selection.kind === "off") {
      setSelectedSubUrl("");
      tracksRef.current?.selectSubtitle(undefined);
    } else if (selection.kind === "external") {
      tracksRef.current?.selectSubtitle(undefined);
      setSelectedSubUrl(selection.url);
    } else {
      setSelectedSubUrl("");
      tracksRef.current?.selectSubtitle(selection.number);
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
    src: resolvedSrc ?? undefined,
    autoPlay: true,
    playsInline: true,
    crossOrigin: "anonymous" as const,
    className: "w-full h-full object-contain bg-canvas",
    onLoadedMetadata: (e: React.SyntheticEvent<HTMLVideoElement>) => {
      const el = e.currentTarget;
      setDuration(el.duration || 0);
      if (fallbackResumeRef.current !== null && fallbackResumeRef.current > 0) {
        el.currentTime = fallbackResumeRef.current;
        fallbackResumeRef.current = null;
        startPositionRef.current = null;
      } else if (
        startPositionRef.current !== null &&
        startPositionRef.current > 0
      ) {
        el.currentTime = startPositionRef.current;
        startPositionRef.current = null;
      }
    },
    onTimeUpdate: (e: React.SyntheticEvent<HTMLVideoElement>) => {
      const nextTime = e.currentTarget.currentTime;
      setCurrentTime(nextTime);
      tracksRef.current?.setPlayhead(nextTime);
    },
    onCanPlay: () => {
      setLoadStage(null);
      setBuffering(false);
      setPlaybackError(null);
    },
    onPlaying: () => {
      setLoadStage(null);
      setBuffering(false);
      setPlaybackError(null);
    },
    onWaiting: () => setBuffering(true),
    onSeeked: () => setBuffering(false),
    onVolumeChange: (e: React.SyntheticEvent<HTMLVideoElement>) => {
      const el = e.currentTarget;
      setMuted(el.muted || el.volume === 0);
    },
    onPlay: () => setPaused(false),
    onPause: () => setPaused(true),
    onEnded: () => {
      setPaused(true);
      setBuffering(false);
      setShowHud(true);
      if (effectiveDuration > 0) {
        void syncProgress(effectiveDuration, effectiveDuration, true);
      }
    },
    onError: (e: React.SyntheticEvent<HTMLVideoElement>) => {
      if (!resolvedSrc) return;
      if (isBrowserMse && !fallbackTriedRef.current) {
        fallbackTriedRef.current = true;
        const cur = videoRef.current?.currentTime ?? 0;
        fallbackResumeRef.current = cur > 0 ? cur : null;
        setIsBrowserMse(false);
        setResolvedSrc(streamUrl);
        toast("Switched to direct stream playback");
        return;
      }
      setLoadStage(null);
      const code = e.currentTarget.error?.code;
      const fallbackMessage =
        code === MediaError.MEDIA_ERR_NETWORK
          ? "Network error while loading stream"
          : code === MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED ||
              code === MediaError.MEDIA_ERR_DECODE
            ? "Browser could not decode this stream format directly"
            : "Playback failed";
      const failedUrl = streamUrl;
      if (failedUrl.startsWith("/stream/")) {
        void probeStreamHttpError(failedUrl).then((httpDetail) => {
          if (activeStreamUrlRef.current !== failedUrl) return;
          const message = httpDetail ?? fallbackMessage;
          setPlaybackError(message);
          toast.error(message);
        });
        return;
      }
      setPlaybackError(fallbackMessage);
      toast.error(fallbackMessage);
    },
  };

  const cueStyle = {
    "--cue-font-size": `${subtitleSettings.size}px`,
    "--cue-bg": `oklch(0 0 0 / ${(subtitleSettings.bgOpacity / 100).toFixed(2)})`,
  } as CSSProperties;

  return (
    <TooltipProvider delay={450} closeDelay={0} timeout={350}>
      <VideoPlayer>
        <Container
          ref={containerRef}
          data-testid="aether-player-overlay"
          style={cueStyle}
          className={cn(
            "aether-player-overlay fixed inset-0 z-50 bg-canvas text-ink overflow-hidden select-none",
            !hudVisible && !paused && "cursor-none",
          )}
          onMouseMove={bumpHud}
        >
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="Space"
            action="togglePaused"
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="k"
            action="togglePaused"
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="m"
            action="toggleMuted"
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="f"
            action="toggleFullscreen"
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="c"
            action="toggleSubtitles"
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="i"
            action="togglePictureInPicture"
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="ArrowLeft"
            action="seekStep"
            value={-10}
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="ArrowRight"
            action="seekStep"
            value={10}
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="j"
            action="seekStep"
            value={-10}
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="l"
            action="seekStep"
            value={10}
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="ArrowUp"
            action="volumeStep"
            value={0.1}
          />
          <Hotkey
            target="document"
            disabled={popover !== null}
            keys="ArrowDown"
            action="volumeStep"
            value={-0.1}
          />
          <Gesture type="doubletap" action="toggleFullscreen" />

          {/* Video.js 10 Player Surface */}
          <div
            onClick={() => setShowHud((h) => !h)}
            className={cn(
              "absolute inset-0 flex items-center justify-center bg-canvas",
              hudVisible || paused ? "cursor-pointer" : "cursor-none",
            )}
          >
            {isHLS ? (
              <HlsJsVideo {...mediaProps}>
                {selectedSubUrl &&
                  !isAssSub &&
                  activeEmbeddedSub === undefined && (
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
                {selectedSubUrl &&
                  !isAssSub &&
                  activeEmbeddedSub === undefined && (
                    <track
                      kind="subtitles"
                      src={withStreamAuth(selectedSubUrl)}
                      default
                      label="Subtitle"
                    />
                  )}
              </Video>
            )}
          </div>

        {/* Loading / buffering indicator */}
        {(loadStage || (buffering && !paused)) && !playbackError && (
          <div className="pointer-events-none absolute inset-0 z-20 flex items-center justify-center">
            <Badge tone="glass" shape="pill" mono className="px-4 py-2">
              {loadStage === "preparing"
                ? "Preparing browser audio…"
                : loadStage === "tracks"
                  ? "Inspecting tracks…"
                  : "Buffering…"}
            </Badge>
          </div>
        )}

        {/* Playback / backend error overlay */}
        {playbackError && (
          <div className="absolute inset-0 z-20 flex items-center justify-center p-6 pointer-events-none">
            <Surface
              variant="elevated"
              radius="3xl"
              padding="lg"
              className="max-w-md w-full space-y-4 text-center pointer-events-auto shadow-modal"
            >
              <div className="text-sm font-semibold text-danger">
                Unable to play stream
              </div>
              <p className="text-xs text-ink-muted break-words font-mono">
                {playbackError}
              </p>
              <div className="flex items-center justify-center gap-2">
                <Button
                  variant="accent"
                  size="sm"
                  onClick={() => setPopover("stream")}
                >
                  Switch Stream
                </Button>
                <Button variant="ghost" size="sm" onClick={handleClose}>
                  Close
                </Button>
              </div>
            </Surface>
          </div>
        )}

        {/* Embedded Container Subtitle Overlay */}
        {activeEmbeddedCue && (
          <div
            aria-hidden="true"
            className={cn(
              "pointer-events-none absolute inset-x-6 z-20 flex justify-center text-center",
              hudVisible ? "bottom-32" : "bottom-10",
            )}
          >
            <span
              className="whitespace-pre-line rounded-lg px-3 py-1.5 text-ink leading-snug max-w-4xl"
              style={{
                fontSize: "var(--cue-font-size)",
                backgroundColor: "var(--cue-bg)",
              }}
            >
              {activeEmbeddedCue.text}
            </span>
          </div>
        )}

        {/* Live Stats for Nerds Overlay */}
        {showStats && (
          <PlayerStatsOverlay
            stream={player.stream}
            currentTime={effectiveCurrentTime}
            duration={effectiveDuration}
            speed={speed}
            browserAudioLabel={browserAudioLabel}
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
          onMouseEnter={() => {
            hudHoveredRef.current = true;
            if (hideHudTimer.current !== null) {
              window.clearTimeout(hideHudTimer.current);
              hideHudTimer.current = null;
            }
          }}
          onMouseLeave={() => {
            hudHoveredRef.current = false;
            scheduleHudHide();
          }}
          className="aether-player-hud aether-player-hud-top absolute inset-x-0 top-0 z-30 p-5 sm:p-7 flex items-center justify-between gap-3 bg-gradient-to-b from-canvas/90 to-transparent"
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
          onMouseEnter={() => {
            hudHoveredRef.current = true;
            if (hideHudTimer.current !== null) {
              window.clearTimeout(hideHudTimer.current);
              hideHudTimer.current = null;
            }
          }}
          onMouseLeave={() => {
            hudHoveredRef.current = false;
            scheduleHudHide();
          }}
          className="aether-player-hud aether-player-hud-bottom absolute inset-x-0 bottom-0 z-30 px-5 sm:px-8 pb-6 pt-10 bg-gradient-to-t from-canvas via-canvas/80 to-transparent"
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
                    if (nextStream.id !== player.stream.id) {
                      fallbackResumeRef.current = null;
                      startPositionRef.current =
                        effectiveCurrentTime > 1 ? effectiveCurrentTime : null;
                      switchPlayerStream(nextStream);
                    }
                  }}
                  embeddedAudio={embeddedAudio}
                  activeAudioId={embeddedSnapshot?.activeAudio}
                  audioBusy={embeddedSnapshot?.audioBusy ?? false}
                  audioWarning={embeddedSnapshot?.audioWarning}
                  onSelectEmbeddedAudio={handleSelectEmbeddedAudio}
                  embeddedSubtitles={embeddedSubtitles}
                  activeEmbeddedSub={activeEmbeddedSub}
                  embeddedSubtitleStatus={embeddedSubtitleStatus}
                  subtitleTracks={subtitleTracks}
                  selectedSubUrl={selectedSubUrl}
                  onSelectSubtitle={handleSelectSubtitle}
                  subtitleSettings={subtitleSettings}
                />

                <Tooltip
                  content={
                    isFullscreen ? "Exit Fullscreen (F)" : "Fullscreen (F)"
                  }
                  container={containerRef}
                >
                  <Button
                    variant="iconSubtle"
                    size="none"
                    onClick={handleFullscreen}
                    aria-label={
                      isFullscreen ? "Exit fullscreen" : "Enter fullscreen"
                    }
                    className="p-2"
                  >
                    <ArrowsExpand className="w-4 h-4" />
                  </Button>
                </Tooltip>
              </div>
            </div>
          </Surface>
        </div>
      </Container>
      </VideoPlayer>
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
