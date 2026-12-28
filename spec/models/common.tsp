using TypeSpec.Http;

namespace Aether;

@format("uuid")
scalar Uuid extends string;

model ErrorDetail {
  code: string;
  message: string;
}

model ErrorEnvelope {
  error: ErrorDetail;
}

@error
model ApiError<Status extends int32> {
  @statusCode
  statusCode: Status;

  @body
  body: ErrorEnvelope;
}

model JsonResponse<Status extends int32, Body> {
  @statusCode
  statusCode: Status;

  @body
  body: Body;
}

model EmptyResponse<Status extends int32> {
  @statusCode
  statusCode: Status;
}

alias BadRequestError = ApiError<400>;
alias UnauthorizedError = ApiError<401>;
alias ForbiddenError = ApiError<403>;
alias NotFoundError = ApiError<404>;
alias ConflictError = ApiError<409>;
alias InternalError = ApiError<500>;
