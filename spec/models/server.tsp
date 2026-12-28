namespace Aether;

model ActiveStream {
  streamId: string;
  mediaFileId: Uuid;
  title: string;
  clientIp: string;
  playbackMode: string;
  bytesServed: int64;
  startedAt: utcDateTime;
}

model ServerTelemetry {
  cpuPercent: float64;
  memoryUsedBytes: int64;
  memoryTotalBytes: int64;
  memoryPercent: float64;
  goroutines: int32;
  activeStreams: ActiveStream[];
  uptimeSeconds: int64;
  timestamp: utcDateTime;
}

model HealthResponse {
  status: string;
  version: string;
  database: string;
  uptimeSeconds: int64;
}

model SearchResponse {
  query: string;
  items: MediaItem[];
  total: int64;
}
