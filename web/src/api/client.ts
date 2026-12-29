import createClient, { type Middleware } from "openapi-fetch";
import createQueryClient from "openapi-react-query";
import type { components, paths } from "./schema";
import { appStore, clearSession, setSession } from "@/state/store";
import { getServerOrigin, resolveServerUrl } from "./origin";

export type Schemas = components["schemas"];
export type MediaItem = Schemas["MediaItem"];
export type MediaDetail = Schemas["MediaDetail"];
export type MediaFile = Schemas["MediaFile"];
export type Season = Schemas["Season"];
export type Episode = Schemas["Episode"];
export type StreamSource = Schemas["StreamSource"];
export type Library = Schemas["Library"];
export type Collection = Schemas["Collection"];
export type Addon = Schemas["Addon"];
export type AddonCatalogRef = Schemas["AddonCatalogRef"];
export type DebridProvider = Schemas["DebridProvider"];
export type DebridAccount = Schemas["DebridAccount"];
export type DebridTestResponse = Schemas["DebridTestResponse"];
export type CatalogSourceSummary = Schemas["CatalogSourceSummary"];
export type CatalogItem = Schemas["CatalogItem"];
export type CatalogBrowseResponse = Schemas["CatalogBrowseResponse"];
export type CatalogSyncStatus = Schemas["CatalogSyncStatus"];
export type SubtitleTrack = Schemas["SubtitleTrack"];
export type DiscoveryProviderKind = Schemas["DiscoveryProviderKind"];
export type ExploreProviderFilter = Schemas["ExploreProviderFilter"];
export type DiscoveryProviderConfig = Schemas["DiscoveryProviderConfig"];
export type DiscoveryProviderTestResponse =
  Schemas["DiscoveryProviderTestResponse"];
export type DiscoveryItem = Schemas["DiscoveryItem"];
export type DiscoveryShelf = Schemas["DiscoveryShelf"];
export type DiscoveryExploreResponse = Schemas["DiscoveryExploreResponse"];
export type CalendarEntry = Schemas["CalendarEntry"];
export type ReleaseCalendarResponse = Schemas["ReleaseCalendarResponse"];
export type EmbeddingStatus = Schemas["EmbeddingStatus"];
export type EmbeddingTestResponse = Schemas["EmbeddingTestResponse"];
export type VibeSearchHit = Schemas["VibeSearchHit"];
export type VibeSearchResponse = Schemas["VibeSearchResponse"];
export type MediaFeedbackKind = Schemas["MediaFeedbackKind"];
export type MediaFeedbackResponse = Schemas["MediaFeedbackResponse"];
export type AudioTrack = Schemas["AudioTrack"];
export type Profile = Schemas["Profile"];
export type User = Schemas["User"];
export type AuthResponse = Schemas["AuthResponse"];
export type ContinueWatchingItem = Schemas["ContinueWatchingItem"];
export type NextUpItem = Schemas["NextUpItem"];
export type HomeHubResponse = Schemas["HomeHubResponse"];
export type ServerTelemetry = Schemas["ServerTelemetry"];
export type ActiveStream = Schemas["ActiveStream"];
export type ServerJob = Schemas["ServerJob"];
export type WatchPartyState = Schemas["WatchPartyState"];
export type MediaSegment = Schemas["MediaSegment"];
export type PlaybackDecisionResponse = Schemas["PlaybackDecisionResponse"];
export type PlaybackOption = Schemas["PlaybackOption"];

let refreshPromise: Promise<string | null> | null = null;

async function refreshAccessToken(): Promise<string | null> {
  if (refreshPromise) return refreshPromise;
  const rt = appStore.state.refreshToken;
  if (!rt) return null;

  refreshPromise = (async () => {
    try {
      const res = await fetch(resolveServerUrl("/api/v1/auth/refresh"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ refreshToken: rt }),
      });
      if (!res.ok) {
        clearSession();
        return null;
      }
      const data = (await res.json()) as AuthResponse;
      setSession(data);
      return data.accessToken;
    } catch {
      return null;
    } finally {
      refreshPromise = null;
    }
  })();

  return refreshPromise;
}

const requestBodies = new WeakMap<Request, ArrayBuffer>();

const authMiddleware: Middleware = {
  async onRequest({ request }) {
    const origin = getServerOrigin();
    let nextReq = request;
    if (origin) {
      const reqUrl = new URL(request.url, window.location.origin);
      if (reqUrl.pathname.startsWith("/api/")) {
        const target = `${origin}${reqUrl.pathname}${reqUrl.search}`;
        if (target !== request.url) {
          const hasBody =
            request.method !== "GET" &&
            request.method !== "HEAD" &&
            request.body !== null;
          const body = hasBody ? await request.arrayBuffer() : undefined;
          nextReq = new Request(target, {
            method: request.method,
            headers: new Headers(request.headers),
            body: body ? body.slice(0) : undefined,
            signal: request.signal,
            credentials: request.credentials,
            redirect: request.redirect,
          });
          if (body) {
            requestBodies.set(nextReq, body);
          }
        }
      }
    }
    const token = appStore.state.accessToken;
    if (token && !nextReq.headers.has("Authorization")) {
      nextReq.headers.set("Authorization", `Bearer ${token}`);
    }
    return nextReq;
  },
  async onResponse({ request, response }) {
    if (response.status !== 401) return response;
    const url = new URL(request.url, window.location.origin);
    if (
      url.pathname.endsWith("/auth/login") ||
      url.pathname.endsWith("/auth/register") ||
      url.pathname.endsWith("/auth/refresh") ||
      url.pathname.endsWith("/auth/device/poll")
    ) {
      return response;
    }
    const nextToken = await refreshAccessToken();
    if (!nextToken) return response;
    const savedBody = requestBodies.get(request);
    const headers = new Headers(request.headers);
    headers.set("Authorization", `Bearer ${nextToken}`);
    const retried =
      request.bodyUsed && savedBody
        ? new Request(request.url, {
            method: request.method,
            headers,
            body: savedBody.slice(0),
            signal: request.signal,
            credentials: request.credentials,
            redirect: request.redirect,
          })
        : new Request(request, { headers });
    return fetch(retried);
  },
};

export const api = createClient<paths>({
  baseUrl: "/api/v1",
});

api.use(authMiddleware);

export const $api = createQueryClient(api);

export function extractErrorMessage(
  error: unknown,
  fallback = "Request failed",
): string {
  if (!error) return fallback;
  if (typeof error === "object" && error !== null) {
    const maybe = error as { error?: { message?: string }; message?: string };
    if (maybe.error?.message) return maybe.error.message;
    if (maybe.message) return maybe.message;
  }
  if (typeof error === "string") return error;
  return fallback;
}

export function withStreamAuth(url: string | undefined | null): string {
  if (!url) return "";
  const token = appStore.state.accessToken;
  if (!url.startsWith("/stream/")) return resolveServerUrl(url);
  const resolved = resolveServerUrl(url);
  if (!token) return resolved;
  const sep = resolved.includes("?") ? "&" : "?";
  return `${resolved}${sep}token=${encodeURIComponent(token)}`;
}
