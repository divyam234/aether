namespace Aether;

enum StreamOrigin {
  local: "local",
  addon: "addon",
  debrid: "debrid",
}

enum PlaybackMode {
  directPlay: "direct_play",
  hls: "hls",
  external: "external",
}

enum DebridProvider {
  realdebrid: "realdebrid",
  torbox: "torbox",
  alldebrid: "alldebrid",
  premiumize: "premiumize",
  debridlink: "debridlink",
  offcloud: "offcloud",
  easydebrid: "easydebrid",
}

model StreamSource {
  id: string;
  origin: StreamOrigin;
  providerName: string;
  title: string;
  url: string;
  cached?: boolean;
  infoHash?: string;
  playbackMode: PlaybackMode;
  container?: string;
  resolution?: string;
  hdrFormat?: string;
  videoCodec?: string;
  audioCodec?: string;
  bitrate?: int64;
  fileSize?: int64;
  edition?: string;
  score: int32;
}

model StreamListResponse {
  mediaItemId: Uuid;
  episodeId?: Uuid;
  streams: StreamSource[];
}

model MediaSubtitleListResponse {
  items: SubtitleTrack[];
}

model AddonCatalogRef {
  type: string;
  id: string;
  name?: string;
  genres: string[];
}

model Addon {
  id: Uuid;
  name: string;
  manifestUrl: string;
  addonId: string;
  version: string;
  description?: string;
  resources: string[];
  types: string[];
  catalogs: AddonCatalogRef[];
  configurable: boolean;
  configureUrl?: string;
  priority: int32;
  enabled: boolean;
  createdAt: utcDateTime;
}

model AddonListResponse {
  items: Addon[];
}

model CreateAddonRequest {
  manifestUrl: string;
  name?: string;
  priority?: int32;
  enabled?: boolean;
}

model UpdateAddonRequest {
  name?: string;
  priority?: int32;
  enabled?: boolean;
}

model DebridAccount {
  id: Uuid;
  provider: DebridProvider;
  label: string;
  keyPreview: string;
  proxyPreview?: string;
  priority: int32;
  enabled: boolean;
  accountStatus?: string;
  accountUsername?: string;
  expiresAt?: utcDateTime;
  lastCheckedAt?: utcDateTime;
  createdAt: utcDateTime;
}

model DebridAccountListResponse {
  items: DebridAccount[];
}

model CreateDebridAccountRequest {
  provider: DebridProvider;
  label?: string;
  apiKey: string;
  proxyUrl?: string;
  priority?: int32;
  enabled?: boolean;
}

model UpdateDebridAccountRequest {
  label?: string;
  apiKey?: string;
  proxyUrl?: string;
  priority?: int32;
  enabled?: boolean;
}

model DebridTestResponse {
  ok: boolean;
  status: string;
  username?: string;
  expiresAt?: utcDateTime;
  message?: string;
}

model CatalogSourceSummary {
  addonId: Uuid;
  addonName: string;
  type: string;
  catalogId: string;
  name: string;
  genres: string[];
}

model CatalogItem {
  id: string;
  kind: MediaKind;
  title: string;
  overview?: string;
  releaseYear?: int32;
  rating?: float64;
  genres: string[];
  posterUrl?: string;
  backdropUrl?: string;
  externalIds: ExternalIds;
  sourceAddonId?: Uuid;
  sourceAddonName: string;
  localMediaId?: Uuid;
  hasLocalFile: boolean;
}

model CatalogBrowseResponse {
  items: CatalogItem[];
  catalogs: CatalogSourceSummary[];
}

model MaterializeCatalogRequest {
  kind: MediaKind;
  externalId: string;
  externalIds?: ExternalIds;
  addonId?: Uuid;
  title?: string;
  overview?: string;
  releaseYear?: int32;
  rating?: float64;
  genres?: string[];
  posterUrl?: string;
  backdropUrl?: string;
}
