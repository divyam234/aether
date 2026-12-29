namespace Aether;

enum MediaKind {
  movie: "movie",
  series: "series",
}

enum LibraryKind {
  movies: "movies",
  series: "series",
  anime: "anime",
  mixed: "mixed",
}

model ExternalIds {
  tmdb?: string;
  imdb?: string;
  tvdb?: string;
  anilist?: string;
}

model MediaItem {
  id: Uuid;
  kind: MediaKind;
  title: string;
  originalTitle?: string;
  overview?: string;
  releaseYear?: int32;
  rating?: float64;
  runtimeSeconds?: int32;
  genres: string[];
  tagline?: string;
  contentRating?: string;
  studios: string[];
  metadataLocked: boolean;
  externalIds: ExternalIds;
  posterUrl?: string;
  backdropUrl?: string;
  accentColor: string;
  createdAt: utcDateTime;
  updatedAt: utcDateTime;
}

model MediaListResponse {
  items: MediaItem[];
  total: int64;
  limit: int32;
  offset: int32;
}

model VideoTrack {
  codec: string;
  width: int32;
  height: int32;
  fps: float64;
  bitrate: int64;
  hdrFormat?: string;
}

model AudioTrack {
  index: int32;
  codec: string;
  language?: string;
  channels: int32;
  title?: string;
}

model SubtitleTrack {
  index: int32;
  codec: string;
  language?: string;
  title?: string;
  url?: string;
}

model MediaFile {
  id: Uuid;
  libraryId: Uuid;
  mediaItemId?: Uuid;
  episodeId?: Uuid;
  filePath: string;
  fileSize: int64;
  fileHash: string;
  container: string;
  resolution?: string;
  hdrFormat?: string;
  bitrate: int64;
  durationSeconds: float64;
  edition?: string;
  video: VideoTrack;
  audioTracks: AudioTrack[];
  subtitleTracks: SubtitleTrack[];
  thumbnailUrl?: string;
  spriteUrl?: string;
  vttUrl?: string;
  missingSince?: utcDateTime;
  createdAt: utcDateTime;
}

model MediaVideo {
  name: string;
  key: string;
  site: string;
  type: string;
  official: boolean;
}

model Episode {
  id: Uuid;
  seasonId: Uuid;
  mediaItemId: Uuid;
  seasonNumber: int32;
  episodeNumber: int32;
  absoluteNumber?: int32;
  title: string;
  overview?: string;
  runtimeSeconds?: int32;
  airDate?: string;
  stillUrl?: string;
  files: MediaFile[];
  progress?: PlaybackProgress;
}

model Season {
  id: Uuid;
  mediaItemId: Uuid;
  seasonNumber: int32;
  title: string;
  overview?: string;
  posterUrl?: string;
  episodes: Episode[];
}

model MediaDetail {
  item: MediaItem;
  files: MediaFile[];
  seasons: Season[];
  credits: MediaCredit[];
  segments: MediaSegment[];
  progress?: PlaybackProgress;
  logoUrl?: string;
  status?: string;
  originalLanguage?: string;
  voteCount?: int32;
  networks: string[];
  creators: string[];
  videos: MediaVideo[];
}

model Library {
  id: Uuid;
  name: string;
  kind: LibraryKind;
  paths: string[];
  autoScan: boolean;
  lastScannedAt?: utcDateTime;
  createdAt: utcDateTime;
}

model LibraryListResponse {
  items: Library[];
}

model CreateLibraryRequest {
  name: string;
  kind: LibraryKind;
  paths: string[];
  autoScan?: boolean;
}

model UpdateLibraryRequest {
  name?: string;
  paths?: string[];
  autoScan?: boolean;
}

model ScanTriggerResponse {
  libraryId: Uuid;
  jobId: int64;
  status: string;
}

model PlaybackProgress {
  profileId: Uuid;
  mediaItemId: Uuid;
  episodeId?: Uuid;
  positionSeconds: float64;
  durationSeconds: float64;
  completed: boolean;
  updatedAt: utcDateTime;
}

model UpdatePlaybackProgressRequest {
  mediaItemId: string;
  episodeId?: Uuid;
  positionSeconds: float64;
  durationSeconds: float64;
  completed?: boolean;
}

model ContinueWatchingItem {
  media: MediaItem;
  episode?: Episode;
  progress: PlaybackProgress;
}

model ContinueWatchingResponse {
  items: ContinueWatchingItem[];
}

enum CollectionKind {
  watchlist: "watchlist",
  custom: "custom",
  smart: "smart",
}

model Collection {
  id: Uuid;
  profileId: Uuid;
  name: string;
  kind: CollectionKind;
  description?: string;
  rules?: SmartCollectionRules;
  itemCount: int64;
  createdAt: utcDateTime;
}

model CollectionListResponse {
  items: Collection[];
}

model CreateCollectionRequest {
  name: string;
  kind: CollectionKind;
  description?: string;
  rules?: SmartCollectionRules;
}

model UpdateCollectionRequest {
  name?: string;
  description?: string;
  rules?: SmartCollectionRules;
}

model AddCollectionItemRequest {
  mediaItemId: string;
}

model CollectionDetailResponse {
  collection: Collection;
  items: MediaItem[];
}
