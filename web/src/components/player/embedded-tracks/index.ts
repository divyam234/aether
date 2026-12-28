/**
 * Entry point of the browser-side embedded-tracks feature. Loaded on demand by
 * AetherPlayerOverlay so mediabunny and WASM audio codecs stay out of the main bundle.
 */
export { createEmbeddedTracks, subtitleId } from "./controller";
export type {
  AudioChoice,
  EmbeddedTracks,
  EmbeddedTracksOptions,
  PlaybackSource,
  SubtitleChoice,
  TracksSnapshot,
  TranscodeCodec,
} from "./controller";
export { getActiveCue } from "./subtitle-text";
export type { TextCue } from "./subtitle-text";
