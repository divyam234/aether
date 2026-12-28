using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace Aether;

@tag("Auth")
@route("/auth")
interface AuthRoutes {
  @post
  @route("/register")
  @operationId("registerUser")
  register(@body body: RegisterRequest):
    | JsonResponse<201, AuthResponse>
    | BadRequestError
    | ForbiddenError
    | ConflictError
    | InternalError;

  @post
  @route("/login")
  @operationId("loginUser")
  login(@body body: LoginRequest):
    | JsonResponse<200, AuthResponse>
    | BadRequestError
    | UnauthorizedError
    | InternalError;

  @post
  @route("/refresh")
  @operationId("refreshToken")
  refresh(@body body: RefreshTokenRequest):
    | JsonResponse<200, AuthResponse>
    | UnauthorizedError
    | InternalError;

  @post
  @route("/logout")
  @operationId("logoutUser")
  @useAuth(BearerAuth)
  logout(@body body: LogoutRequest):
    | EmptyResponse<204>
    | BadRequestError
    | UnauthorizedError
    | InternalError;

  @post
  @route("/password")
  @operationId("changePassword")
  @useAuth(BearerAuth)
  changePassword(@body body: ChangePasswordRequest):
    | EmptyResponse<204>
    | BadRequestError
    | UnauthorizedError
    | InternalError;

  @get
  @route("/me")
  @operationId("getCurrentUser")
  @useAuth(BearerAuth)
  me(): JsonResponse<200, User> | UnauthorizedError | InternalError;

  @post
  @route("/device/code")
  @operationId("startDeviceCode")
  startDeviceCode(@body body: DeviceCodeStartRequest):
    | JsonResponse<201, DeviceCodeStartResponse>
    | BadRequestError
    | InternalError;

  @post
  @route("/device/poll")
  @operationId("pollDeviceCode")
  pollDeviceCode(@body body: DeviceCodePollRequest):
    | JsonResponse<200, DeviceCodePollResponse>
    | NotFoundError
    | InternalError;

  @post
  @route("/device/authorize")
  @operationId("authorizeDeviceCode")
  @useAuth(BearerAuth)
  authorizeDeviceCode(@body body: DeviceCodeAuthorizeRequest):
    | EmptyResponse<204>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;
}

@tag("Profiles")
@route("/profiles")
@useAuth(BearerAuth)
interface ProfileRoutes {
  @get
  @operationId("listProfiles")
  list(): JsonResponse<200, ProfileListResponse> | UnauthorizedError | InternalError;

  @post
  @operationId("createProfile")
  create(@body body: CreateProfileRequest):
    | JsonResponse<201, Profile>
    | BadRequestError
    | UnauthorizedError
    | InternalError;

  @post
  @route("/{profileId}/select")
  @operationId("selectProfile")
  select(
    @path profileId: Uuid,
    @body body: SelectProfileRequest,
  ):
    | JsonResponse<200, AuthResponse>
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @delete
  @route("/{profileId}")
  @operationId("deleteProfile")
  delete(@path profileId: Uuid):
    | EmptyResponse<204>
    | BadRequestError
    | UnauthorizedError
    | NotFoundError
    | InternalError;
}

@tag("Users")
@route("/users")
@useAuth(BearerAuth)
interface UserAdminRoutes {
  @get
  @operationId("listUsers")
  list(): JsonResponse<200, UserListResponse> | UnauthorizedError | ForbiddenError | InternalError;

  @patch(#{ implicitOptionality: false })
  @route("/{userId}/role")
  @operationId("updateUserRole")
  updateRole(
    @path userId: Uuid,
    @body body: UpdateUserRoleRequest,
  ):
    | JsonResponse<200, User>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;

  @delete
  @route("/{userId}")
  @operationId("deleteUser")
  delete(@path userId: Uuid):
    | EmptyResponse<204>
    | BadRequestError
    | UnauthorizedError
    | ForbiddenError
    | NotFoundError
    | InternalError;
}
