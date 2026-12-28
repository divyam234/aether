namespace Aether;

enum StreamOrigin {
  local: "local",
  addon: "addon",
}

enum PlaybackMode {
  directPlay: "direct_play",
  remux: "remux",
  hls: "hls",
  external: "external",
}

model StreamSource {
  id: string;
  origin: StreamOrigin;
  providerName: string;
  title: string;
  url: string;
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

model Addon {
  id: Uuid;
  name: string;
  manifestUrl: string;
  addonId: string;
  version: string;
  description?: string;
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
