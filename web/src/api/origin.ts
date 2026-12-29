const SERVER_STORAGE_KEY = "aether.serverOrigin";
const DEFAULT_DESKTOP_SERVER = "http://127.0.0.1:8096";

interface OxreactNativeApi {
  modules?: readonly string[];
  invoke?: (
    module: string,
    command: string,
    args?: Record<string, unknown>,
  ) => Promise<unknown>;
}

interface StartupConfig {
  serverUrl?: string;
  initialRoute?: string;
}

function getOxreactNative(): OxreactNativeApi | null {
  if (typeof globalThis === "undefined") return null;
  const api = (globalThis as Record<PropertyKey, unknown>)[
    Symbol.for("oxreact.native")
  ];
  if (!api || typeof api !== "object") return null;
  return api as OxreactNativeApi;
}

export function isOxreactDesktop(): boolean {
  return getOxreactNative() !== null;
}

export function isOxreactNativeVideo(): boolean {
  return (
    typeof HTMLVideoElement !== "undefined" &&
    "oxreactNativeVideo" in HTMLVideoElement.prototype
  );
}

export function normalizeServerOrigin(raw: string): string | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  try {
    const parsed = new URL(trimmed);
    if (
      (parsed.protocol !== "http:" && parsed.protocol !== "https:") ||
      !parsed.hostname ||
      parsed.username ||
      parsed.password ||
      parsed.search ||
      parsed.hash
    ) {
      return null;
    }
    if (parsed.pathname && parsed.pathname !== "/") {
      return null;
    }
    return parsed.origin;
  } catch {
    return null;
  }
}

let cachedOrigin: string | null = null;
let initialDesktopRoute: string | null = null;

function readInitialOrigin(): string {
  if (!isOxreactDesktop()) return "";
  try {
    const stored = window.localStorage.getItem(SERVER_STORAGE_KEY);
    if (stored) {
      const norm = normalizeServerOrigin(stored);
      if (norm) return norm;
    }
  } catch {
    // Ignore storage access failures.
  }
  return DEFAULT_DESKTOP_SERVER;
}

export function getServerOrigin(): string {
  if (cachedOrigin === null) {
    cachedOrigin = readInitialOrigin();
  }
  return cachedOrigin;
}

export function setServerOrigin(raw: string): string | null {
  const norm = normalizeServerOrigin(raw);
  if (!norm) return null;
  cachedOrigin = norm;
  try {
    window.localStorage.setItem(SERVER_STORAGE_KEY, norm);
  } catch {
    // Ignore storage access failures.
  }
  return norm;
}

export function getInitialDesktopRoute(): string | null {
  return initialDesktopRoute;
}

export function resolveServerUrl(url: string): string {
  if (!url) return "";
  if (
    url.startsWith("http://") ||
    url.startsWith("https://") ||
    url.startsWith("blob:") ||
    url.startsWith("data:")
  ) {
    return url;
  }
  const origin = getServerOrigin();
  if (!origin) return url;
  if (url.startsWith("/")) {
    return `${origin}${url}`;
  }
  return `${origin}/${url}`;
}

export async function initDesktopRuntime(): Promise<void> {
  if (!isOxreactDesktop()) return;
  cachedOrigin = readInitialOrigin();
  const native = getOxreactNative();
  if (!native?.invoke || !native.modules?.includes("aether")) return;
  try {
    const config = (await native.invoke(
      "aether",
      "startup_config",
      {},
    )) as StartupConfig | null;
    if (config?.serverUrl) {
      const norm = normalizeServerOrigin(config.serverUrl);
      if (norm) {
        cachedOrigin = norm;
        try {
          window.localStorage.setItem(SERVER_STORAGE_KEY, norm);
        } catch {
          // Ignore storage access failures.
        }
      }
    }
    if (config?.initialRoute && config.initialRoute.startsWith("/")) {
      initialDesktopRoute = config.initialRoute;
    }
  } catch {
    // Keep stored or default desktop origin if startup_config is unavailable.
  }
}
