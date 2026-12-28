using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace Aether;

@tag("Discovery")
@useAuth(BearerAuth)
interface DiscoveryRoutes {
  @get
  @route("/home")
  @operationId("getHomeHub")
  home(): JsonResponse<200, HomeHubResponse> | UnauthorizedError | InternalError;

  @get
  @route("/genres")
  @operationId("listGenres")
  genres(): JsonResponse<200, GenreListResponse> | UnauthorizedError | InternalError;

  @get
  @route("/people/{personId}")
  @operationId("getPersonDetail")
  person(@path personId: Uuid):
    | JsonResponse<200, PersonDetailResponse>
    | UnauthorizedError
    | NotFoundError
    | InternalError;
}

@tag("Profiles")
@route("/profiles")
@useAuth(BearerAuth)
interface ProfileManageRoutes {
  @patch(#{ implicitOptionality: false })
  @route("/{profileId}")
  @operationId("updateProfile")
  update(
    @path profileId: Uuid,
    @body body: UpdateProfileRequest,
  ):
    | JsonResponse<200, Profile>
    | BadRequestError
    | UnauthorizedError
    | NotFoundError
    | InternalError;
}

@tag("Media")
@route("/media")
@useAuth(BearerAuth)
interface MediaManageRoutes {
  @patch(#{ implicitOptionality: false })
  @route("/{mediaId}")
  @operationId("updateMediaMetadata")
  update(
    @path mediaId: Uuid,
    @body body: UpdateMediaRequest,
  ):
    | JsonResponse<200, MediaItem>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @post
  @route("/{mediaId}/identify")
  @operationId("identifyMedia")
  identify(
    @path mediaId: Uuid,
    @body body: IdentifyMediaRequest,
  ):
    | JsonResponse<202, ScanTriggerResponse>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @post
  @route("/{mediaId}/refresh")
  @operationId("refreshMedia")
  refresh(@path mediaId: Uuid):
    | JsonResponse<202, ScanTriggerResponse>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @get
  @route("/{mediaId}/similar")
  @operationId("getSimilarMedia")
  similar(
    @path mediaId: Uuid,
    @query @minValue(1) @maxValue(50) limit?: int32 = 12,
  ):
    | JsonResponse<200, MediaListResponse>
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @get
  @route("/{mediaId}/segments")
  @operationId("listMediaSegments")
  listSegments(
    @path mediaId: Uuid,
    @query episodeId?: Uuid,
  ):
    | JsonResponse<200, SegmentListResponse>
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @put
  @route("/{mediaId}/segments")
  @operationId("replaceMediaSegments")
  replaceSegments(
    @path mediaId: Uuid,
    @body body: UpsertSegmentsRequest,
  ):
    | JsonResponse<200, SegmentListResponse>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @post
  @route("/{mediaId}/playback-info")
  @operationId("getPlaybackInfo")
  playbackInfo(
    @path mediaId: Uuid,
    @body body: PlaybackDecisionRequest,
  ):
    | JsonResponse<200, PlaybackDecisionResponse>
    | UnauthorizedError
    | NotFoundError
    | InternalError;
  @get
  @route("/{mediaId}/feedback")
  @operationId("getMediaFeedback")
  getFeedback(@path mediaId: Uuid):
    | JsonResponse<200, MediaFeedbackResponse>
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @put
  @route("/{mediaId}/feedback")
  @operationId("setMediaFeedback")
  setFeedback(
    @path mediaId: Uuid,
    @body body: SetMediaFeedbackRequest,
  ):
    | JsonResponse<200, MediaFeedbackResponse>
    | BadRequestError
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @delete
  @route("/{mediaId}/feedback")
  @operationId("deleteMediaFeedback")
  deleteFeedback(@path mediaId: Uuid):
    | EmptyResponse<204>
    | UnauthorizedError
    | NotFoundError
    | InternalError;
}

@tag("Playback")
@route("/playback")
@useAuth(BearerAuth)
interface PlaybackExtendedRoutes {
  @get
  @route("/next-up")
  @operationId("getNextUp")
  nextUp(
    @query @minValue(1) @maxValue(50) limit?: int32 = 20,
  ): JsonResponse<200, NextUpResponse> | UnauthorizedError | InternalError;

  @post
  @route("/played")
  @operationId("markPlayed")
  markPlayed(@body body: MarkPlayedRequest):
    | EmptyResponse<204>
    | BadRequestError
    | UnauthorizedError
    | NotFoundError
    | InternalError;
}

@tag("WatchParty")
@route("/watch-party")
@useAuth(BearerAuth)
interface WatchPartyRoutes {
  @post
  @operationId("createWatchParty")
  create(@body body: CreateWatchPartyRequest):
    | JsonResponse<201, WatchPartyState>
    | BadRequestError
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @get
  @route("/{code}")
  @operationId("getWatchParty")
  get(@path code: string):
    | JsonResponse<200, WatchPartyState>
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @post
  @route("/{code}/join")
  @operationId("joinWatchParty")
  join(@path code: string):
    | JsonResponse<200, WatchPartyState>
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @post
  @route("/{code}/state")
  @operationId("updateWatchPartyState")
  updateState(
    @path code: string,
    @body body: UpdateWatchPartyStateRequest,
  ):
    | JsonResponse<200, WatchPartyState>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @delete
  @route("/{code}/leave")
  @operationId("leaveWatchParty")
  leave(@path code: string):
    | EmptyResponse<204>
    | UnauthorizedError
    | NotFoundError
    | InternalError;
}

@tag("Server")
@route("/server")
@useAuth(BearerAuth)
interface ServerAdminRoutes {
  @get
  @route("/jobs")
  @operationId("listServerJobs")
  jobs(
    @query @minValue(1) @maxValue(100) limit?: int32 = 30,
  ): JsonResponse<200, ServerJobListResponse> | UnauthorizedError | ForbiddenError | InternalError;

  @post
  @route("/streams/{streamId}/stop")
  @operationId("stopActiveStream")
  stopStream(@path streamId: string):
    | EmptyResponse<204>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;
}

@tag("Catalog")
@route("/catalog")
@useAuth(BearerAuth)
interface CatalogRoutes {
  @get
  @route("/browse")
  @operationId("browseCatalogs")
  browse(
    @query kind?: MediaKind,
    @query addonId?: Uuid,
    @query catalogId?: string,
    @query genre?: string,
    @query search?: string,
    @query @minValue(0) skip?: int32 = 0,
  ): JsonResponse<200, CatalogBrowseResponse> | UnauthorizedError | InternalError;

  @post
  @route("/materialize")
  @operationId("materializeCatalogItem")
  materialize(@body body: MaterializeCatalogRequest):
    | JsonResponse<200, MediaItem>
    | BadRequestError
    | UnauthorizedError
    | InternalError;

  @get
  @route("/sync/status")
  @operationId("getCatalogSyncStatus")
  syncStatus(): JsonResponse<200, CatalogSyncStatus> | UnauthorizedError | InternalError;

  @post
  @route("/sync")
  @operationId("triggerCatalogSync")
  triggerSync():
    | JsonResponse<202, ScanTriggerResponse>
    | UnauthorizedError
    | ForbiddenError
    | InternalError;
}

@tag("Discovery")
@useAuth(BearerAuth)
interface ExploreDiscoveryRoutes {
  @get
  @route("/discover/explore")
  @operationId("exploreDiscovery")
  explore(
    @query kind?: MediaKind,
    @query provider?: ExploreProviderFilter,
    @query genre?: string,
    @query yearMin?: int32,
    @query yearMax?: int32,
    @query minRating?: float64,
    @query season?: string,
    @query seasonYear?: int32,
    @query sort?: string,
  ): JsonResponse<200, DiscoveryExploreResponse> | UnauthorizedError | InternalError;

  @get
  @route("/discover/calendar")
  @operationId("getReleaseCalendar")
  calendar(
    @query @minValue(1) @maxValue(30) days?: int32 = 14,
    @query kind?: MediaKind,
    @query trackedOnly?: boolean = false,
  ): JsonResponse<200, ReleaseCalendarResponse> | UnauthorizedError | InternalError;

  @get
  @route("/discovery/providers")
  @operationId("listDiscoveryProviders")
  listProviders(): JsonResponse<200, DiscoveryProviderListResponse> | UnauthorizedError | InternalError;

  @put
  @route("/discovery/providers/{provider}")
  @operationId("upsertDiscoveryProvider")
  upsertProvider(
    @path provider: DiscoveryProviderKind,
    @body body: UpsertDiscoveryProviderRequest,
  ):
    | JsonResponse<200, DiscoveryProviderConfig>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | InternalError;

  @post
  @route("/discovery/providers/{provider}/test")
  @operationId("testDiscoveryProvider")
  testProvider(@path provider: DiscoveryProviderKind):
    | JsonResponse<200, DiscoveryProviderTestResponse>
    | UnauthorizedError
    | ForbiddenError
    | InternalError;

  @get
  @route("/discovery/lists")
  @operationId("listCuratedLists")
  listLists(): JsonResponse<200, CuratedListResponse> | UnauthorizedError | InternalError;

  @post
  @route("/discovery/lists")
  @operationId("createCuratedList")
  createList(@body body: CreateCuratedListRequest):
    | JsonResponse<201, CuratedList>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | InternalError;

  @patch(#{ implicitOptionality: false })
  @route("/discovery/lists/{listId}")
  @operationId("updateCuratedList")
  updateList(
    @path listId: Uuid,
    @body body: UpdateCuratedListRequest,
  ):
    | JsonResponse<200, CuratedList>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @delete
  @route("/discovery/lists/{listId}")
  @operationId("deleteCuratedList")
  deleteList(@path listId: Uuid):
    | EmptyResponse<204>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;
}

@tag("Discovery")
@useAuth(BearerAuth)
interface SemanticEmbeddingRoutes {
  @get
  @route("/ai/embeddings/status")
  @operationId("getEmbeddingStatus")
  status(): JsonResponse<200, EmbeddingStatus> | UnauthorizedError | InternalError;

  @put
  @route("/ai/embeddings/config")
  @operationId("updateEmbeddingConfig")
  updateConfig(@body body: UpdateEmbeddingConfigRequest):
    | JsonResponse<200, EmbeddingStatus>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | InternalError;

  @post
  @route("/ai/embeddings/test")
  @operationId("testEmbeddingProvider")
  test():
    | JsonResponse<200, EmbeddingTestResponse>
    | UnauthorizedError
    | ForbiddenError
    | InternalError;

  @post
  @route("/ai/embeddings/reindex")
  @operationId("reindexEmbeddings")
  reindex():
    | JsonResponse<202, EmbeddingStatus>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | InternalError;

  @get
  @route("/search/vibe")
  @operationId("vibeSearch")
  vibeSearch(
    @query q: string,
    @query kind?: MediaKind,
    @query @minValue(1) @maxValue(48) limit?: int32 = 18,
  ):
    | JsonResponse<200, VibeSearchResponse>
    | BadRequestError
    | UnauthorizedError
    | InternalError;
}
