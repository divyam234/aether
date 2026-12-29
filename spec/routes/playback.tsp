using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace Aether;

@tag("Playback")
interface PlaybackRoutes {
  @get
  @route("/media/{mediaId}/streams")
  @operationId("resolveMediaStreams")
  @useAuth(BearerAuth)
  resolveStreams(
    @path mediaId: string,
    @query episodeId?: Uuid,
  ):
    | JsonResponse<200, StreamListResponse>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @get
  @route("/media/{mediaId}/subtitles")
  @operationId("listMediaSubtitles")
  @useAuth(BearerAuth)
  listSubtitles(
    @path mediaId: string,
    @query episodeId?: Uuid,
  ):
    | JsonResponse<200, MediaSubtitleListResponse>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @put
  @route("/playback/progress")
  @operationId("updatePlaybackProgress")
  @useAuth(BearerAuth)
  updateProgress(@body body: UpdatePlaybackProgressRequest):
    | JsonResponse<200, PlaybackProgress>
    | BadRequestError
    | UnauthorizedError
    | InternalError;

  @get
  @route("/playback/continue-watching")
  @operationId("getContinueWatching")
  @useAuth(BearerAuth)
  continueWatching(
    @query @minValue(1) @maxValue(100) limit?: int32 = 20,
  ): JsonResponse<200, ContinueWatchingResponse> | UnauthorizedError | InternalError;
}

@tag("Server")
interface ServerRoutes {
  @get
  @route("/health")
  @operationId("getHealth")
  health(): JsonResponse<200, HealthResponse> | InternalError;

  @get
  @route("/server/telemetry")
  @operationId("getServerTelemetry")
  @useAuth(BearerAuth)
  telemetry(): JsonResponse<200, ServerTelemetry> | UnauthorizedError | InternalError;
}
