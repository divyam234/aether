/**
 * Coordinates audio and subtitle tracks stored inside a Matroska/WebM video file completely
 * in the browser over HTTP Range requests.
 */

import { audioDetail, languageKey, trackTitle } from "./labels";
import { HttpStatusError, MatroskaFile, RangeReader } from "./matroska";
import type { MkvTrack } from "./matroska";
import {
  Mp4File,
  mp4AudioPlaysNatively,
  mp4SubtitleFormat,
  type Mp4Track,
} from "./mp4";
import type {
  AudioMode,
  AudioTrackInfo,
  RemuxSession,
  TranscodeCodec,
} from "./remux-session";
export type { TranscodeCodec };
import { blockToCue, mergeOverlapping, subtitleFormat } from "./subtitle-text";
import type { TextCue } from "./subtitle-text";

export interface AudioChoice {
  id: number;
  label: string;
  detail: string;
  language?: string;
  mode: AudioMode;
  transcodeCodec?: TranscodeCodec;
}

export interface SubtitleChoice {
  id: string;
  number: number;
  label: string;
  language?: string;
  supported: boolean;
}

export interface TracksSnapshot {
  audio: AudioChoice[];
  activeAudio?: number;
  audioBusy: boolean;
  audioWarning?: string;
  subtitles: SubtitleChoice[];
  cues: TextCue[];
  activeSubtitle?: number;
  subtitleStatus: "idle" | "loading" | "ready" | "error";
}

export interface PlaybackSource {
  src: string;
  type?: string;
  error?: string;
}

export interface EmbeddedTracksOptions {
  url: string;
  locale: string;
  trackName: (number: number) => string;
  preferredAudioLanguage?: string;
  onStage?: (stage: "preparing") => void;
}

const EMBEDDED_PREFIX = "embedded:";
const LOOKAHEAD = 120;
const SEEK_JUMP = 10;
const READY_AHEAD = 0;
const FORWARD_START = 1;
const MAX_CUE_SECONDS = 8;
const NEAR_AHEAD = 10;
const FIRST_READ_BYTES = 5 * 1024 * 1024;
const RETRY_AFTER_ERROR_MS = 10_000;

export const subtitleId = (number: number) => `${EMBEDDED_PREFIX}${number}`;

const NATIVE_AUDIO = new Set([
  "A_AAC",
  "A_OPUS",
  "A_VORBIS",
  "A_FLAC",
  "A_MPEG/L3",
  "A_MPEG/L2",
]);

function playsNatively(codecId: string): boolean {
  return NATIVE_AUDIO.has(codecId) || codecId.startsWith("A_PCM/");
}

interface TrackCues {
  raw: TextCue[];
  seen: Set<string>;
  covered: [number, number][];
  backTried: Set<number>;
}

function addCovered(
  ranges: [number, number][],
  from: number,
  to: number,
): void {
  ranges.push([from, to]);
  ranges.sort((a, b) => a[0] - b[0]);
  const merged: [number, number][] = [];
  for (const range of ranges) {
    const last = merged[merged.length - 1];
    if (last && range[0] <= last[1]) last[1] = Math.max(last[1], range[1]);
    else merged.push([range[0], range[1]]);
  }
  ranges.length = 0;
  ranges.push(...merged);
}

function firstGap(
  ranges: [number, number][],
  from: number,
  to: number,
): number | undefined {
  let at = from;
  for (const [start, end] of ranges) {
    if (end <= at) continue;
    if (start > at) break;
    at = end;
  }
  return at < to ? at : undefined;
}

function nextCoveredStart(ranges: [number, number][], at: number): number {
  for (const [start] of ranges) if (start > at) return start;
  return Number.POSITIVE_INFINITY;
}

export class EmbeddedTracks {
  private snapshot: TracksSnapshot = {
    audio: [],
    audioBusy: false,
    subtitles: [],
    cues: [],
    subtitleStatus: "idle",
  };
  private listeners = new Set<() => void>();
  private disposed = false;

  private mkv?: MatroskaFile;
  private mp4?: Mp4File;
  private session?: RemuxSession;
  private fallbackListeners = new Set<(source: PlaybackSource) => void>();
  private subtitleTracks = new Map<number, MkvTrack>();
  private mp4SubtitleTracks = new Map<number, Mp4Track>();
  private cues = new Map<number, TrackCues>();
  private playhead = 0;
  private fillAbort?: AbortController;
  private pumping = false;
  private publishTimer?: ReturnType<typeof setTimeout>;
  private retryAt = 0;
  private video?: HTMLVideoElement;
  private resumeAt?: number;

  constructor(private readonly options: EmbeddedTracksOptions) {}

  subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };

  getSnapshot = (): TracksSnapshot => this.snapshot;

  private update(patch: Partial<TracksSnapshot>): void {
    if (this.disposed) return;
    this.snapshot = { ...this.snapshot, ...patch };
    for (const listener of this.listeners) listener();
  }

  onFallback(listener: (source: PlaybackSource) => void): () => void {
    this.fallbackListeners.add(listener);
    return () => {
      this.fallbackListeners.delete(listener);
    };
  }

  async load(signal: AbortSignal): Promise<PlaybackSource> {
    const { url, locale, trackName } = this.options;
    const direct: PlaybackSource = { src: url };
    const reader = new RangeReader(url, { signal });
    let mkv: MatroskaFile | undefined;
    try {
      mkv = await MatroskaFile.open(reader);
    } catch (err) {
      if (err instanceof HttpStatusError) {
        return { src: url, error: err.detail || err.message };
      }
    }
    if (signal.aborted || this.disposed) return direct;

    if (mkv) {
      this.mkv = mkv;

      const subtitles: SubtitleChoice[] = [];
      let index = 0;
      for (const track of mkv.info.tracks) {
        if (track.type !== "subtitle") continue;
        this.subtitleTracks.set(track.number, track);
        subtitles.push({
          id: subtitleId(track.number),
          number: track.number,
          label: trackTitle(track, index++, locale, trackName),
          language: languageKey(track.language),
          supported: subtitleFormat(track) !== undefined,
        });
      }
      this.update({ subtitles });
      if (subtitles.some((subtitle) => subtitle.supported)) void mkv.loadCues();

      const audio = mkv.info.tracks.filter((track) => track.type === "audio");
      const needsRemux =
        audio.length >= 2 ||
        (audio.length === 1 && !playsNatively(audio[0].codecId));
      if (!needsRemux) return direct;
      this.options.onStage?.("preparing");
      return (await this.startRemux(signal)) ?? direct;
    }

    let mp4: Mp4File;
    try {
      mp4 = await Mp4File.open(reader);
    } catch (err) {
      if (err instanceof HttpStatusError) {
        return { src: url, error: err.detail || err.message };
      }
      return direct;
    }
    if (signal.aborted || this.disposed) return direct;
    this.mp4 = mp4;

    const subtitles: SubtitleChoice[] = [];
    let index = 0;
    for (const track of mp4.info.tracks) {
      if (track.type !== "subtitle") continue;
      this.mp4SubtitleTracks.set(track.number, track);
      subtitles.push({
        id: subtitleId(track.number),
        number: track.number,
        label: trackTitle(track, index++, locale, trackName),
        language: languageKey(track.language),
        supported: mp4SubtitleFormat(track) !== undefined,
      });
    }
    this.update({ subtitles });

    const audio = mp4.info.tracks.filter((track) => track.type === "audio");
    const needsRemux =
      audio.length >= 2 ||
      (audio.length === 1 && !mp4AudioPlaysNatively(audio[0].codec));
    if (!needsRemux) return direct;
    this.options.onStage?.("preparing");
    return (await this.startRemux(signal)) ?? direct;
  }

  private async startRemux(
    signal: AbortSignal,
  ): Promise<PlaybackSource | undefined> {
    try {
      const { RemuxSession } = await import("./remux-session");
      if (!RemuxSession.isSupported()) return undefined;
      const preferred = this.options.preferredAudioLanguage;
      const enabledFlagOffsets = (this.mkv?.info.tracks ?? [])
        .filter((track) => track.type === "audio")
        .map((track) => track.disabledFlagOffset)
        .filter((offset): offset is number => offset !== undefined);
      const session = await RemuxSession.open(this.options.url, {
        signal,
        enabledFlagOffsets,
        pickAudio: (tracks) =>
          preferred
            ? tracks.find(
                (track) =>
                  track.mode !== "unsupported" &&
                  languageKey(track.language) === preferred,
              )?.id
            : undefined,
      });
      if (signal.aborted || this.disposed) {
        session.dispose();
        return undefined;
      }
      const playable = session.audioTracks.filter(
        (track) => track.mode !== "unsupported",
      );
      const choices = session.audioTracks.map((track, index) =>
        this.audioChoice(track, index),
      );
      if (playable.length === 0) {
        const codecs = Array.from(
          new Set(
            session.audioTracks.map((track) => track.codec.toUpperCase()),
          ),
        ).join(", ");
        const audioWarning = `Audio codec (${codecs || "unknown"}) isn't supported in browsers — switch to an AC-3, E-AC-3, DTS, or AAC stream`;
        this.update({ audio: choices, audioWarning });
        session.dispose();
        return undefined;
      }
      this.session = session;
      session.onError((error) => {
        console.warn("[aether-player] falling back to direct playback:", error);
        this.fallBack();
      });
      session.onAudioChange((id) => this.update({ activeAudio: id }));
      this.update({
        audio: choices,
        activeAudio: session.activeAudio,
        audioWarning: undefined,
      });
      return { src: session.objectUrl, type: "video/mp4" };
    } catch (error) {
      console.warn(
        "[aether-player] browser audio track selection unavailable:",
        error,
      );
      const audioWarning =
        error instanceof Error && error.message
          ? error.message
          : "Browser audio remux unavailable";
      this.update({ audioWarning });
      return undefined;
    }
  }

  private audioChoice(track: AudioTrackInfo, index: number): AudioChoice {
    const { locale, trackName } = this.options;
    return {
      id: track.id,
      label: trackTitle(track, index, locale, trackName),
      detail: audioDetail(track.codec, track.channels),
      language: languageKey(track.language),
      mode: track.mode,
      transcodeCodec: track.transcodeCodec,
    };
  }

  private fallBack(): void {
    if (this.disposed || !this.session) return;
    this.resumeAt = this.video?.currentTime || undefined;
    this.session.dispose();
    this.session = undefined;
    this.update({ audio: [], activeAudio: undefined, audioBusy: false });
    for (const listener of this.fallbackListeners) {
      listener({ src: this.options.url });
    }
  }

  attachVideo(video: HTMLVideoElement | null): void {
    this.video = video ?? undefined;
    if (video) this.session?.attach(video);
  }

  takeResumeTime(): number | undefined {
    const time = this.resumeAt;
    this.resumeAt = undefined;
    return time;
  }

  async selectAudio(id: number): Promise<boolean> {
    const session = this.session;
    if (
      !session ||
      this.snapshot.audioBusy ||
      id === this.snapshot.activeAudio
    ) {
      return true;
    }
    const track = session.audioTracks.find((candidate) => candidate.id === id);
    if (!track || track.mode === "unsupported") return false;
    this.update({ audioBusy: true });
    try {
      await session.selectAudio(id);
      this.update({ activeAudio: id });
      return true;
    } catch (error) {
      console.warn("[aether-player] could not switch audio track:", error);
      return false;
    } finally {
      this.update({ audioBusy: false });
    }
  }

  selectSubtitle(number: number | undefined): void {
    if (number === this.snapshot.activeSubtitle) return;
    this.fillAbort?.abort();
    const mkvTrack =
      number === undefined ? undefined : this.subtitleTracks.get(number);
    const mp4Track =
      number === undefined ? undefined : this.mp4SubtitleTracks.get(number);
    const supported =
      (mkvTrack && subtitleFormat(mkvTrack)) ||
      (mp4Track && mp4SubtitleFormat(mp4Track));
    if (number !== undefined && !supported) {
      this.update({
        activeSubtitle: undefined,
        cues: [],
        subtitleStatus: "idle",
      });
      return;
    }
    this.update({
      activeSubtitle: number,
      cues: number === undefined ? [] : this.merged(number),
      subtitleStatus: number === undefined ? "idle" : "loading",
    });
    if (number !== undefined) {
      this.retryAt = 0;
      void this.pump();
    }
  }

  setPlayhead(time: number): void {
    const jumped = Math.abs(time - this.playhead) > SEEK_JUMP;
    this.playhead = time;
    if (this.snapshot.activeSubtitle === undefined) return;
    if (jumped) this.fillAbort?.abort();
    if (!this.pumping && Date.now() >= this.retryAt) void this.pump();
  }

  private merged(number: number): TextCue[] {
    return mergeOverlapping(this.cues.get(number)?.raw ?? []);
  }

  private setStatus(status: "loading" | "ready"): void {
    const current = this.snapshot;
    if (
      current.activeSubtitle === undefined ||
      current.subtitleStatus === "error"
    ) {
      return;
    }
    if (current.subtitleStatus !== status) {
      this.update({ subtitleStatus: status });
    }
  }

  private publish(): void {
    if (this.publishTimer) return;
    this.publishTimer = setTimeout(() => {
      this.publishTimer = undefined;
      const number = this.snapshot.activeSubtitle;
      if (number !== undefined) {
        this.update({ cues: this.merged(number) });
      }
    }, 250);
  }

  private async pump(): Promise<void> {
    if (this.pumping || (!this.mkv && !this.mp4)) return;
    this.pumping = true;
    try {
      for (;;) {
        const number = this.snapshot.activeSubtitle;
        if (number === undefined || this.disposed) break;
        const stored = this.cues.get(number) ?? {
          raw: [],
          seen: new Set<string>(),
          covered: [],
          backTried: new Set<number>(),
        };
        this.cues.set(number, stored);
        const forwardFrom = Math.max(0, this.playhead - FORWARD_START);
        const near = firstGap(
          stored.covered,
          forwardFrom,
          this.playhead + NEAR_AHEAD,
        );
        if (near !== undefined) {
          if (near <= this.playhead + READY_AHEAD) this.setStatus("loading");
          await this.fill(number, stored, near, {
            until: this.playhead + NEAR_AHEAD,
          });
          continue;
        }
        const backGap = firstGap(
          stored.covered,
          Math.max(0, this.playhead - MAX_CUE_SECONDS),
          forwardFrom,
        );
        if (
          backGap !== undefined &&
          !stored.backTried.has(Math.floor(backGap))
        ) {
          stored.backTried.add(Math.floor(backGap));
          const end = nextCoveredStart(stored.covered, backGap);
          await this.fill(number, stored, backGap, {
            until: end,
            quiet: true,
            stopBefore: true,
          });
          continue;
        }
        const far = firstGap(
          stored.covered,
          forwardFrom,
          this.playhead + LOOKAHEAD / 2,
        );
        if (far === undefined) break;
        await this.fill(number, stored, far, {
          until: this.playhead + LOOKAHEAD,
          quiet: true,
        });
      }
      if (
        this.snapshot.activeSubtitle !== undefined &&
        this.snapshot.subtitleStatus !== "error"
      ) {
        this.update({
          subtitleStatus: "ready",
          cues: this.merged(this.snapshot.activeSubtitle),
        });
      }
    } catch (error) {
      if (!this.disposed) {
        console.warn("[aether-player] could not read subtitles:", error);
        this.retryAt = Date.now() + RETRY_AFTER_ERROR_MS;
        this.update({ subtitleStatus: "error" });
      }
    } finally {
      this.pumping = false;
    }
  }

  private async fill(
    number: number,
    stored: TrackCues,
    from: number,
    opts: { until: number; quiet?: boolean; stopBefore?: boolean },
  ): Promise<boolean> {
    if (this.mp4) {
      return this.fillMp4(this.mp4, number, stored, from, opts);
    }
    const { until, quiet = false, stopBefore = false } = opts;
    const mkv = this.mkv;
    const track = this.subtitleTracks.get(number);
    const format = track && subtitleFormat(track);
    if (!mkv || !track || !format) return true;
    const controller = new AbortController();
    this.fillAbort = controller;
    const offset = await mkv.clusterOffsetFor(from);
    if (offset === undefined) return true;
    if (!quiet) mkv.prefetch(offset, FIRST_READ_BYTES);
    let firstCluster: number | undefined;
    let lastCluster = from;
    try {
      const result = await mkv.scan(offset, new Set([number]), {
        signal: controller.signal,
        onCluster: (time) => {
          firstCluster ??= time;
          lastCluster = time;
          if (!quiet && time > this.playhead + READY_AHEAD) {
            this.setStatus("ready");
          }
          return stopBefore ? time < until : time <= until;
        },
        onBlock: (block) => {
          const cue = blockToCue(block, format);
          if (!cue) return;
          const key = `${cue.start}|${cue.end}|${cue.text}`;
          if (stored.seen.has(key)) return;
          stored.seen.add(key);
          stored.raw.push(cue);
          this.publish();
        },
      });
      if (firstCluster === undefined) {
        addCovered(stored.covered, from, Number.POSITIVE_INFINITY);
      } else {
        addCovered(
          stored.covered,
          firstCluster,
          result.reachedEnd ? Number.POSITIVE_INFINITY : lastCluster,
        );
      }
      return true;
    } catch (error) {
      if (controller.signal.aborted) return false;
      throw error;
    }
  }

  private async fillMp4(
    mp4: Mp4File,
    number: number,
    stored: TrackCues,
    from: number,
    {
      until,
      quiet = false,
      stopBefore = false,
    }: { until: number; quiet?: boolean; stopBefore?: boolean },
  ): Promise<boolean> {
    const controller = new AbortController();
    this.fillAbort = controller;
    try {
      const result = await mp4.readSubtitleRange(number, from, until, {
        signal: controller.signal,
        stopBefore,
        onCue: (cue) => {
          const key = `${cue.start}|${cue.end}|${cue.text}`;
          if (stored.seen.has(key)) return;
          stored.seen.add(key);
          stored.raw.push(cue);
          if (!quiet && cue.start > this.playhead + READY_AHEAD) {
            this.setStatus("ready");
          }
          this.publish();
        },
      });
      const start =
        result.firstTime !== undefined
          ? Math.min(from, result.firstTime)
          : from;
      const end = result.reachedEnd
        ? Number.POSITIVE_INFINITY
        : Math.max(result.lastTime, until);
      addCovered(stored.covered, start, end);
      return true;
    } catch (error) {
      if (controller.signal.aborted) return false;
      throw error;
    }
  }

  dispose(): void {
    this.disposed = true;
    this.fillAbort?.abort();
    clearTimeout(this.publishTimer);
    this.session?.dispose();
    this.session = undefined;
    this.listeners.clear();
    this.fallbackListeners.clear();
  }
}

export function createEmbeddedTracks(
  options: EmbeddedTracksOptions,
): EmbeddedTracks {
  return new EmbeddedTracks(options);
}
