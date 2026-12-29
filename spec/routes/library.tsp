using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace Aether;

@tag("Libraries")
@route("/libraries")
@useAuth(BearerAuth)
interface LibraryRoutes {
  @get
  @operationId("listLibraries")
  list(): JsonResponse<200, LibraryListResponse> | UnauthorizedError | InternalError;

  @post
  @operationId("createLibrary")
  create(@body body: CreateLibraryRequest):
    | JsonResponse<201, Library>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | InternalError;

  @patch(#{ implicitOptionality: false })
  @route("/{libraryId}")
  @operationId("updateLibrary")
  update(
    @path libraryId: Uuid,
    @body body: UpdateLibraryRequest,
  ):
    | JsonResponse<200, Library>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @delete
  @route("/{libraryId}")
  @operationId("deleteLibrary")
  delete(@path libraryId: Uuid):
    | EmptyResponse<204>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @post
  @route("/{libraryId}/scan")
  @operationId("triggerLibraryScan")
  scan(@path libraryId: Uuid):
    | JsonResponse<202, ScanTriggerResponse>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;
}

@tag("Media")
@route("/media")
@useAuth(BearerAuth)
interface MediaRoutes {
  @get
  @operationId("listMedia")
  list(
    @query kind?: MediaKind,
    @query libraryId?: Uuid,
    @query genre?: string,
    @query sort?: string,
    @query @minValue(1) @maxValue(200) limit?: int32 = 40,
    @query @minValue(0) offset?: int32 = 0,
  ): JsonResponse<200, MediaListResponse> | UnauthorizedError | InternalError;

  @get
  @route("/{mediaId}")
  @operationId("getMediaDetail")
  get(@path mediaId: string):
    | JsonResponse<200, MediaDetail>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @delete
  @route("/{mediaId}")
  @operationId("deleteMediaItem")
  delete(@path mediaId: string):
    | EmptyResponse<204>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;
}

@tag("Collections")
@route("/collections")
@useAuth(BearerAuth)
interface CollectionRoutes {
  @get
  @operationId("listCollections")
  list(): JsonResponse<200, CollectionListResponse> | UnauthorizedError | InternalError;

  @post
  @operationId("createCollection")
  create(@body body: CreateCollectionRequest):
    | JsonResponse<201, Collection>
    | BadRequestError
    | UnauthorizedError
    | InternalError;

  @get
  @route("/{collectionId}")
  @operationId("getCollection")
  get(@path collectionId: Uuid):
    | JsonResponse<200, CollectionDetailResponse>
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @patch(#{ implicitOptionality: false })
  @route("/{collectionId}")
  @operationId("updateCollection")
  update(
    @path collectionId: Uuid,
    @body body: UpdateCollectionRequest,
  ):
    | JsonResponse<200, Collection>
    | BadRequestError
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @delete
  @route("/{collectionId}")
  @operationId("deleteCollection")
  delete(@path collectionId: Uuid):
    | EmptyResponse<204>
    | BadRequestError
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @post
  @route("/{collectionId}/items")
  @operationId("addCollectionItem")
  addItem(
    @path collectionId: Uuid,
    @body body: AddCollectionItemRequest,
  ):
    | EmptyResponse<204>
    | BadRequestError
    | UnauthorizedError
    | NotFoundError
    | InternalError;

  @delete
  @route("/{collectionId}/items/{mediaItemId}")
  @operationId("removeCollectionItem")
  removeItem(
    @path collectionId: Uuid,
    @path mediaItemId: string,
  ): EmptyResponse<204> | UnauthorizedError | NotFoundError | InternalError;
}

@tag("Addons")
@route("/addons")
@useAuth(BearerAuth)
interface AddonRoutes {
  @get
  @operationId("listAddons")
  list(): JsonResponse<200, AddonListResponse> | UnauthorizedError | InternalError;

  @post
  @operationId("createAddon")
  create(@body body: CreateAddonRequest):
    | JsonResponse<201, Addon>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | ConflictError
    | InternalError;

  @patch(#{ implicitOptionality: false })
  @route("/{addonId}")
  @operationId("updateAddon")
  update(
    @path addonId: Uuid,
    @body body: UpdateAddonRequest,
  ):
    | JsonResponse<200, Addon>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @delete
  @route("/{addonId}")
  @operationId("deleteAddon")
  delete(@path addonId: Uuid):
    | EmptyResponse<204>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;
}

@tag("Debrid")
@route("/debrid")
@useAuth(BearerAuth)
interface DebridRoutes {
  @get
  @operationId("listDebridAccounts")
  list(): JsonResponse<200, DebridAccountListResponse> | UnauthorizedError | InternalError;

  @post
  @operationId("createDebridAccount")
  create(@body body: CreateDebridAccountRequest):
    | JsonResponse<201, DebridAccount>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | InternalError;

  @patch(#{ implicitOptionality: false })
  @route("/{accountId}")
  @operationId("updateDebridAccount")
  update(
    @path accountId: Uuid,
    @body body: UpdateDebridAccountRequest,
  ):
    | JsonResponse<200, DebridAccount>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @delete
  @route("/{accountId}")
  @operationId("deleteDebridAccount")
  delete(@path accountId: Uuid):
    | EmptyResponse<204>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @post
  @route("/{accountId}/test")
  @operationId("testDebridAccount")
  test(@path accountId: Uuid):
    | JsonResponse<200, DebridTestResponse>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;
}
