import {
  type CSSProperties,
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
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
import { isOxreactNativeVideo } from "@/api/origin";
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
import type {
  AudioChoice,
  EmbeddedTracks,
  SubtitleChoice,
  TextCue,
  TracksSnapshot,
} from "./embedded-tracks";
import {
  PlayerPopovers,
  type PlayerPopoverKind,
  type SubtitleSelection,
} from "./PlayerPopovers";
import {
  type NativeVideoStats,
  PlayerStatsOverlay,
} from "./PlayerStatsOverlay";
import { PlayerTimeline } from "./PlayerTimeline";

const IS_OXREACT_DESKTOP_BUILD = import.meta.env.VITE_OXREACT_DESKTOP === "1";

const BrowserVideoSurface = lazy(() => import("./BrowserVideoSurface"));

function findActiveCue(cues: readonly TextCue[], time: number): TextCue | null {
  let lo = 0;
  let hi = cues.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    const cue = cues[mid];
    if (time < cue.start) {
      hi = mid - 1;
    } else if (time > cue.end) {
      lo = mid + 1;
    } else {
      return cue;
    }
  }
  return null;
}

interface OxreactNativeTrack {
  id: string;
  label: string;
  language: string;
  codec?: string;
  enabled?: boolean;
  mode?: "disabled" | "hidden" | "showing";
}

interface OxreactNativeVideoElement extends Omit<
  HTMLVideoElement,
  "audioTracks" | "textTracks"
> {
  audioTracks?: ArrayLike<OxreactNativeTrack> & {
    onchange?: (() => void) | null;
  };
  textTracks?: TextTrackList & {
    onchange?: (() => void) | null;
  };
  oxreactAddExternalSubtitle?: (url: string, title?: string) => void;
  oxreactSetSubtitleStyle?: (style: {
    fontSizePx: number;
    bgOpacity: number;
  }) => void;
  oxreactSetTargetSize?: (width: number, height: number) => void;
  oxreactGetStats?: () => NativeVideoStats | null;
}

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

  const nativeVideo = useMemo(() => isOxreactNativeVideo(), []);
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
  const currentTimeRef = useRef(0);
  const hudVisibleRef = useRef(true);
  const showStatsRef = useRef(false);
  const segmentsRef = useRef<MediaSegment[]>([]);
  const activeEmbeddedSubRef = useRef<number | undefined>(undefined);
  const activeProfileRef = useRef(activeProfile);
  const [currentTime, setCurrentTime] = useState(0);
  const [activeSkipSegment, setActiveSkipSegment] =
    useState<MediaSegment | null>(null);
  const [duration, setDuration] = useState(0);
  const [speed, setSpeed] = useState(1);
  const [showHud, setShowHud] = useState(true);
  const [popover, setPopover] = useState<PlayerPopoverKind>(null);
  const [showStats, setShowStats] = useState(false);
  const [selectedSubUrl, setSelectedSubUrl] = useState("");
  const [resolvedSrc, setResolvedSrc] = useState<string | null>(() =>
    isHLS || nativeVideo ? streamUrl : null,
  );
  const [isBrowserMse, setIsBrowserMse] = useState(false);
  const [loadStage, setLoadStage] = useState<LoadStage>(() =>
    isHLS || nativeVideo ? null : "tracks",
  );
  const [playbackError, setPlaybackError] = useState<string | null>(null);
  const [embeddedSnapshot, setEmbeddedSnapshot] =
    useState<TracksSnapshot | null>(null);
  const [nativeAudioTracks, setNativeAudioTracks] = useState<AudioChoice[]>([]);
  const [nativeActiveAudio, setNativeActiveAudio] = useState<
    number | undefined
  >(undefined);
  const [nativeSubTracks, setNativeSubTracks] = useState<SubtitleChoice[]>([]);
  const [nativeActiveSub, setNativeActiveSub] = useState<number | undefined>(
    undefined,
  );
  const [nativeStats, setNativeStats] = useState<NativeVideoStats | null>(null);
  const [partyState, setPartyState] = useState<WatchPartyState | null>(null);
  const [joinCode, setJoinCode] = useState("");

  useEffect(() => {
    preferredAudioLangRef.current =
      activeProfile?.preferences?.preferredAudioLang || undefined;
    activeProfileRef.current = activeProfile;
  }, [activeProfile]);

  useEffect(() => {
    return () => {
      if (hideHudTimer.current !== null) {
        window.clearTimeout(hideHudTimer.current);
      }
    };
  }, []);

  // Inspect Matroska/WebM container tracks directly in-browser over HTTP Range requests.
  // Skipped on Oxreact native video where libmpv demuxes & decodes directly.
  useEffect(() => {
    activeStreamUrlRef.current = streamUrl;
    if (IS_OXREACT_DESKTOP_BUILD || nativeVideo || isHLS) {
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
  }, [streamUrl, isHLS, nativeVideo]);

  // Sync Oxreact native subtitle styling, target size, tracks, and telemetry stats.
  const syncNativeTracks = useCallback(() => {
    if (!nativeVideo) return;
    const el = videoRef.current as OxreactNativeVideoElement | null;
    if (!el) return;
    const audioOut: AudioChoice[] = [];
    let activeAud: number | undefined;
    if (el.audioTracks) {
      for (let i = 0; i < el.audioTracks.length; i++) {
        const t = el.audioTracks[i];
        const numeric = Number(t.id);
        audioOut.push({
          id: numeric,
          label: t.label || t.language || `Track ${t.id}`,
          detail: t.codec || "Direct Play",
          language: t.language || undefined,
          mode: "direct",
        });
        if (t.enabled) activeAud = numeric;
      }
    }
    const subOut: SubtitleChoice[] = [];
    let activeSub: number | undefined;
    if (el.textTracks) {
      for (let i = 0; i < el.textTracks.length; i++) {
        const t = el.textTracks[i] as unknown as OxreactNativeTrack;
        const numeric = Number(t.id);
        subOut.push({
          id: `native:${t.id}`,
          number: numeric,
          label: t.label || t.language || `Subtitle ${t.id}`,
          language: t.language || undefined,
          supported: true,
        });
        if (t.mode === "showing") activeSub = numeric;
      }
    }
    setNativeAudioTracks(audioOut);
    setNativeActiveAudio(activeAud);
    setNativeSubTracks(subOut);
    setNativeActiveSub(activeSub);
  }, [nativeVideo]);

  useEffect(() => {
    if (!nativeVideo) return;
    const el = videoRef.current as OxreactNativeVideoElement | null;
    el?.oxreactSetSubtitleStyle?.({
      fontSizePx: subtitleSettings.size,
      bgOpacity: subtitleSettings.bgOpacity / 100,
    });
  }, [
    nativeVideo,
    subtitleSettings.size,
    subtitleSettings.bgOpacity,
    resolvedSrc,
  ]);

  useEffect(() => {
    if (!nativeVideo) return undefined;
    const updateSize = () => {
      const el = videoRef.current as OxreactNativeVideoElement | null;
      const box = containerRef.current;
      if (!el?.oxreactSetTargetSize || !box) return;
      const rect = box.getBoundingClientRect();
      const dpr = window.devicePixelRatio || 1;
      el.oxreactSetTargetSize(
        Math.round(rect.width * dpr),
        Math.round(rect.height * dpr),
      );
    };
    updateSize();
    window.addEventListener("resize", updateSize);
    document.addEventListener("fullscreenchange", updateSize);
    return () => {
      window.removeEventListener("resize", updateSize);
      document.removeEventListener("fullscreenchange", updateSize);
    };
  }, [nativeVideo, resolvedSrc]);

  useEffect(() => {
    if (!nativeVideo || !showStats) return undefined;
    const read = () => {
      const el = videoRef.current as OxreactNativeVideoElement | null;
      setNativeStats(el?.oxreactGetStats?.() ?? null);
    };
    read();
    const id = window.setInterval(read, 1000);
    return () => window.clearInterval(id);
  }, [nativeVideo, showStats]);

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
          supportedVideoCodecs: nativeVideo
            ? ["h264", "hevc", "vp9", "av1", "mpeg2video", "vc1"]
            : ["h264", "hevc", "vp9", "av1"],
          supportedAudioCodecs: nativeVideo
            ? [
                "aac",
                "opus",
                "flac",
                "mp3",
                "ac3",
                "eac3",
                "dts",
                "truehd",
                "vorbis",
              ]
            : ["aac", "opus", "flac", "mp3", "ac3", "eac3"],
          supportedContainers: nativeVideo
            ? ["mp4", "webm", "mkv", "ts", "avi"]
            : ["mp4", "webm", "mkv"],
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

  const embeddedAudio = nativeVideo
    ? nativeAudioTracks
    : (embeddedSnapshot?.audio ?? []);
  const embeddedSubtitles = nativeVideo
    ? nativeSubTracks
    : (embeddedSnapshot?.subtitles ?? []);
  const activeEmbeddedSub = nativeVideo
    ? nativeActiveSub
    : embeddedSnapshot?.activeSubtitle;
  useEffect(() => {
    segmentsRef.current = segments;
  }, [segments]);
  useEffect(() => {
    activeEmbeddedSubRef.current = activeEmbeddedSub;
  }, [activeEmbeddedSub]);
  useEffect(() => {
    showStatsRef.current = showStats;
    if (showStats) {
      setCurrentTime(currentTimeRef.current);
    }
  }, [showStats]);
  const embeddedSubtitleStatus = nativeVideo
    ? "ready"
    : (embeddedSnapshot?.subtitleStatus ?? "idle");

  const activeEmbeddedCue = useMemo(() => {
    if (!embeddedSnapshot || embeddedSnapshot.activeSubtitle === undefined) {
      return null;
    }
    return findActiveCue(embeddedSnapshot.cues, currentTime);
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

  // Dynamically mount JASSUB for external ASS/SSA subtitle rendering (browser only; libmpv uses native libass)
  useEffect(() => {
    if (IS_OXREACT_DESKTOP_BUILD || nativeVideo || !isAssSub || !selectedSubUrl)
      return undefined;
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
  }, [isAssSub, selectedSubUrl, nativeVideo]);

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
  // on web, playback hotkeys are handled by Video.js 10 <Hotkey>; in Oxreact native mode,
  // bind lightweight playback shortcuts directly.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        if (popover !== null || document.fullscreenElement) return;
        e.preventDefault();
        const v = videoRef.current;
        if (v && v.duration > 0) void syncProgress(v.currentTime, v.duration);
        closePlayer();
        return;
      }
      if (!nativeVideo || popover !== null) return;
      const v = videoRef.current;
      if (!v) return;
      switch (e.key) {
        case " ":
        case "k":
        case "K":
          e.preventDefault();
          if (v.paused) void v.play();
          else v.pause();
          break;
        case "m":
        case "M":
          e.preventDefault();
          v.muted = !v.muted;
          setMuted(v.muted);
          break;
        case "f":
        case "F":
          e.preventDefault();
          if (document.fullscreenElement) {
            void document.exitFullscreen().catch(() => undefined);
          } else {
            void containerRef.current?.requestFullscreen();
          }
          break;
        case "ArrowLeft":
        case "j":
        case "J":
          e.preventDefault();
          v.currentTime = Math.max(0, v.currentTime - 10);
          setCurrentTime(v.currentTime);
          break;
        case "ArrowRight":
        case "l":
        case "L":
          e.preventDefault();
          v.currentTime = v.currentTime + 10;
          setCurrentTime(v.currentTime);
          break;
        case "ArrowUp":
          e.preventDefault();
          v.volume = Math.min(1, v.volume + 0.1);
          break;
        case "ArrowDown":
          e.preventDefault();
          v.volume = Math.max(0, v.volume - 0.1);
          break;
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [popover, syncProgress, nativeVideo]);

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

  // Auto-skip and skip-pill tracking run directly in onTimeUpdate via refs so hidden HUD stays idle.
  const hudVisible = showHud || paused || popover !== null;
  useEffect(() => {
    hudVisibleRef.current = hudVisible;
    if (hudVisible) {
      setCurrentTime(currentTimeRef.current);
    }
  }, [hudVisible]);

  const handleClose = () => {
    if (document.fullscreenElement) {
      void document.exitFullscreen().catch(() => undefined);
    }
    if (effectiveDuration > 0) {
      void syncProgress(currentTimeRef.current, effectiveDuration);
    }
    closePlayer();
  };

  const handleTogglePlay = () => {
    const v = videoRef.current;
    if (!v) return;
    const pos = currentTimeRef.current;
    const willPlay = v.paused;
    if (willPlay) {
      void v.play();
    } else {
      v.pause();
      if (effectiveDuration > 0) {
        void syncProgress(pos, effectiveDuration);
      }
    }
    if (partyState) {
      void api.POST("/watch-party/{code}/state", {
        params: { path: { code: partyState.code } },
        body: {
          isPlaying: willPlay,
          positionSeconds: pos,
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
    currentTimeRef.current = clamped;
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
    if (nativeVideo) {
      const el = videoRef.current as OxreactNativeVideoElement | null;
      if (el?.audioTracks) {
        for (let i = 0; i < el.audioTracks.length; i++) {
          const track = el.audioTracks[i];
          track.enabled = Number(track.id) === id;
        }
        setNativeActiveAudio(id);
      }
      return;
    }
    void tracksRef.current?.selectAudio(id).then((ok) => {
      if (!ok) {
        toast.error("Could not switch to that audio track");
      }
    });
  };

  const handleSelectSubtitle = (selection: SubtitleSelection) => {
    if (nativeVideo) {
      const el = videoRef.current as OxreactNativeVideoElement | null;
      if (selection.kind === "off") {
        setSelectedSubUrl("");
        setNativeActiveSub(undefined);
        if (el?.textTracks) {
          for (let i = 0; i < el.textTracks.length; i++) {
            (el.textTracks[i] as unknown as OxreactNativeTrack).mode =
              "disabled";
          }
        }
      } else if (selection.kind === "external") {
        setSelectedSubUrl(selection.url);
        const match = subtitleTracks.find((t) => t.url === selection.url);
        el?.oxreactAddExternalSubtitle?.(
          withStreamAuth(selection.url),
          match?.title || match?.language || "Subtitle",
        );
      } else {
        setSelectedSubUrl("");
        setNativeActiveSub(selection.number);
        if (el?.textTracks) {
          for (let i = 0; i < el.textTracks.length; i++) {
            const t = el.textTracks[i] as unknown as OxreactNativeTrack;
            t.mode = Number(t.id) === selection.number ? "showing" : "disabled";
          }
        }
      }
      return;
    }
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
      if (nativeVideo) {
        syncNativeTracks();
        const nativeEl = el as OxreactNativeVideoElement;
        if (nativeEl.audioTracks) {
          nativeEl.audioTracks.onchange = syncNativeTracks;
        }
        if (nativeEl.textTracks) {
          nativeEl.textTracks.onchange = syncNativeTracks;
        }
      }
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
      currentTimeRef.current = nextTime;
      tracksRef.current?.setPlayhead(nextTime);
      const segs = segmentsRef.current;
      const autoSeg = segs.find(
        (s) =>
          (s.kind === "intro" || s.kind === "credits") &&
          nextTime >= s.startSeconds &&
          nextTime < s.endSeconds - 1,
      );
      if (autoSeg && !autoSkippedRef.current.has(autoSeg.id)) {
        const prefs = activeProfileRef.current?.preferences;
        const shouldSkip =
          (autoSeg.kind === "intro" && prefs?.autoSkipIntro) ||
          (autoSeg.kind === "credits" && prefs?.autoSkipCredits);
        if (shouldSkip) {
          autoSkippedRef.current.add(autoSeg.id);
          e.currentTarget.currentTime = autoSeg.endSeconds;
          currentTimeRef.current = autoSeg.endSeconds;
          setCurrentTime(autoSeg.endSeconds);
          toast(
            autoSeg.kind === "intro"
              ? "Auto-skipped intro"
              : "Auto-skipped credits",
          );
          return;
        }
      }
      const nextSkip =
        segs.find(
          (seg) =>
            (seg.kind === "intro" ||
              seg.kind === "credits" ||
              seg.kind === "recap") &&
            nextTime >= seg.startSeconds &&
            nextTime < seg.endSeconds - 1,
        ) ?? null;
      setActiveSkipSegment((prev) =>
        prev?.id === nextSkip?.id ? prev : nextSkip,
      );
      if (
        hudVisibleRef.current ||
        showStatsRef.current ||
        (!nativeVideo && activeEmbeddedSubRef.current !== undefined)
      ) {
        setCurrentTime(nextTime);
      }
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

  const playerHudAndOverlays = (
    <>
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
          nativeStats={nativeVideo ? nativeStats : undefined}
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
          <Tooltip content="Close (Esc)" side="bottom" container={containerRef}>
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
                      currentTimeRef.current > 1
                        ? currentTimeRef.current
                        : null;
                    switchPlayerStream(nextStream);
                  }
                }}
                embeddedAudio={embeddedAudio}
                activeAudioId={
                  nativeVideo
                    ? nativeActiveAudio
                    : embeddedSnapshot?.activeAudio
                }
                audioBusy={
                  nativeVideo ? false : (embeddedSnapshot?.audioBusy ?? false)
                }
                audioWarning={
                  nativeVideo ? undefined : embeddedSnapshot?.audioWarning
                }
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
    </>
  );

  if (IS_OXREACT_DESKTOP_BUILD || nativeVideo) {
    return (
      <TooltipProvider delay={450} closeDelay={0} timeout={350}>
        <div
          ref={containerRef}
          data-testid="aether-player-overlay"
          style={cueStyle}
          className={cn(
            "aether-player-overlay fixed inset-0 z-50 bg-canvas text-ink overflow-hidden select-none",
            !hudVisible && !paused && "cursor-none",
          )}
          onMouseMove={bumpHud}
        >
          <div
            onClick={() => setShowHud((h) => !h)}
            onDoubleClick={handleFullscreen}
            className={cn(
              "absolute inset-0 flex items-center justify-center bg-canvas",
              hudVisible || paused ? "cursor-pointer" : "cursor-none",
            )}
          >
            <video
              {...mediaProps}
              className="w-full h-full object-fill bg-canvas"
            />
          </div>
          {playerHudAndOverlays}
        </div>
      </TooltipProvider>
    );
  }

  return (
    <TooltipProvider delay={450} closeDelay={0} timeout={350}>
      <Suspense fallback={null}>
        <BrowserVideoSurface
          containerRef={containerRef}
          cueStyle={cueStyle}
          hudVisible={hudVisible}
          paused={paused}
          popover={popover}
          isHLS={isHLS}
          selectedSubUrl={selectedSubUrl}
          isAssSub={isAssSub}
          activeEmbeddedSub={activeEmbeddedSub}
          mediaProps={mediaProps}
          onBumpHud={bumpHud}
          onToggleHud={() => setShowHud((h) => !h)}
        >
          {playerHudAndOverlays}
        </BrowserVideoSurface>
      </Suspense>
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
