using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace Aether;

@tag("Search")
@route("/search")
@useAuth(BearerAuth)
interface SearchRoutes {
  @get
  @operationId("searchMedia")
  search(
    @query q: string,
    @query kind?: MediaKind,
    @query @minValue(1) @maxValue(100) limit?: int32 = 25,
  ): JsonResponse<200, SearchResponse> | BadRequestError | UnauthorizedError | InternalError;
}
