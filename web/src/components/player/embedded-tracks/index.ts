/**
 * Entry point of the browser-side embedded-tracks feature. Loaded on demand by
 * AetherPlayerOverlay so mediabunny and @mediabunny/ac3 stay out of the main bundle.
 */
export { createEmbeddedTracks, subtitleId } from "./controller";
export type {
  AudioChoice,
  EmbeddedTracks,
  EmbeddedTracksOptions,
  PlaybackSource,
  SubtitleChoice,
  TracksSnapshot,
} from "./controller";
export { getActiveCue } from "./subtitle-text";
export type { TextCue } from "./subtitle-text";
