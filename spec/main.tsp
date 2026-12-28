import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "./models/common.tsp";
import "./models/auth.tsp";
import "./models/media.tsp";
import "./models/stream.tsp";
import "./models/server.tsp";
import "./models/discovery.tsp";
import "./routes/auth.tsp";
import "./routes/library.tsp";
import "./routes/playback.tsp";
import "./routes/search.tsp";
import "./routes/discovery.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@service(#{ title: "AETHER Media Server API" })
@info(#{
  version: "1.0.0",
  summary: "High-performance self-hosted media server and streaming platform API",
})
@server("/api/v1", "AETHER API v1")
namespace Aether;
