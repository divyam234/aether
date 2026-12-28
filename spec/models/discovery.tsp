namespace Aether;

model ProfilePreferences {
  preferredAudioLang?: string;
  preferredSubtitleLang?: string;
  autoSkipIntro: boolean;
  autoSkipCredits: boolean;
  autoPlayNext: boolean;
  maxBitrate?: int64;
  directPlayOnly: boolean;
}

model UpdateProfileRequest {
  name?: string;
  avatarUrl?: string;
  accentColor?: string;
  pin?: string;
  isKids?: boolean;
  maxContentRating?: string;
  preferences?: ProfilePreferences;
}

enum SegmentKind {
  intro: "intro",
  recap: "recap",
  credits: "credits",
  preview: "preview",
  chapter: "chapter",
}

model MediaSegment {
  id: Uuid;
  mediaItemId: Uuid;
  episodeId?: Uuid;
  kind: SegmentKind;
  title?: string;
  startSeconds: float64;
  endSeconds: float64;
  source: string;
}

model UpsertSegmentInput {
  kind: SegmentKind;
  title?: string;
  startSeconds: float64;
  endSeconds: float64;
  source?: string;
}

model UpsertSegmentsRequest {
  episodeId?: Uuid;
  segments: UpsertSegmentInput[];
}

model SegmentListResponse {
  items: MediaSegment[];
}

model Person {
  id: Uuid;
  name: string;
  bio?: string;
  profileUrl?: string;
}

model MediaCredit {
  person: Person;
  role: string;
  characterName?: string;
  order: int32;
}

model PersonDetailResponse {
  person: Person;
  credits: MediaItem[];
}

model UpdateMediaRequest {
  title?: string;
  originalTitle?: string;
  overview?: string;
  tagline?: string;
  releaseYear?: int32;
  rating?: float64;
  contentRating?: string;
  genres?: string[];
  studios?: string[];
  externalIds?: ExternalIds;
  accentColor?: string;
  metadataLocked?: boolean;
}

model IdentifyMediaRequest {
  tmdbId?: string;
  imdbId?: string;
  tvdbId?: string;
  anilistId?: string;
  query?: string;
  year?: int32;
}

model MarkPlayedRequest {
  mediaItemId: Uuid;
  episodeId?: Uuid;
  seasonNumber?: int32;
  played: boolean;
}

model NextUpItem {
  media: MediaItem;
  episode: Episode;
  lastWatchedAt: utcDateTime;
}

model NextUpResponse {
  items: NextUpItem[];
}

model GenreSummary {
  name: string;
  itemCount: int64;
  backdropUrl?: string;
}

model GenreListResponse {
  items: GenreSummary[];
}

model HomeHubResponse {
  hero?: MediaItem;
  continueWatching: ContinueWatchingItem[];
  nextUp: NextUpItem[];
  recentlyAddedMovies: MediaItem[];
  recentlyAddedSeries: MediaItem[];
  topRated: MediaItem[];
}

model SmartCollectionRules {
  mediaKind?: MediaKind;
  genres?: string[];
  minRating?: float64;
  minYear?: int32;
  maxYear?: int32;
  hdrOnly?: boolean;
  unwatchedOnly?: boolean;
  sortBy?: string;
  limit?: int32;
}

model PlaybackDecisionRequest {
  episodeId?: Uuid;
  supportedVideoCodecs: string[];
  supportedAudioCodecs: string[];
  supportedContainers: string[];
  maxBitrate?: int64;
}

model PlaybackOption {
  mediaFileId: Uuid;
  decision: PlaybackMode;
  reason: string;
  streamUrl: string;
  hlsUrl: string;
  container: string;
  videoCodec: string;
  audioCodec?: string;
  resolution?: string;
  hdrFormat?: string;
  bitrate: int64;
  subtitleTracks: SubtitleTrack[];
  vttUrl?: string;
  spriteUrl?: string;
}

model PlaybackDecisionResponse {
  mediaItemId: Uuid;
  episodeId?: Uuid;
  recommended?: PlaybackOption;
  options: PlaybackOption[];
  segments: MediaSegment[];
}

model WatchPartyState {
  code: string;
  hostProfileId: Uuid;
  mediaItemId: Uuid;
  episodeId?: Uuid;
  isPlaying: boolean;
  positionSeconds: float64;
  playbackRate: float64;
  updatedAt: utcDateTime;
  participants: string[];
}

model CreateWatchPartyRequest {
  mediaItemId: Uuid;
  episodeId?: Uuid;
}

model UpdateWatchPartyStateRequest {
  isPlaying: boolean;
  positionSeconds: float64;
  playbackRate?: float64;
}

model ServerJob {
  id: int64;
  kind: string;
  queue: string;
  state: string;
  attempt: int32;
  createdAt: utcDateTime;
  attemptedAt?: utcDateTime;
}

model ServerJobListResponse {
  items: ServerJob[];
  activeCount: int64;
  pendingCount: int64;
}
