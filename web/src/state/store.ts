import { Store } from "@tanstack/react-store";
import type {
  AuthResponse,
  Episode,
  MediaItem,
  Profile,
  StreamSource,
  User,
} from "@/api/client";
import {
  ACCENT_PRESETS,
  DEFAULT_ACCENT,
  normalizeAccentColor,
} from "@/styles/color";

export { ACCENT_PRESETS, DEFAULT_ACCENT, normalizeAccentColor };

export interface SubtitleSettings {
  size: number;
  bgOpacity: number;
}

export interface PlayerLaunchState {
  media: MediaItem;
  episode?: Episode;
  stream: StreamSource;
  allStreams: StreamSource[];
  startPositionSeconds?: number;
  watchPartyCode?: string;
}

export interface TelemetryPoint {
  cpu: number;
  mem: number;
  streams: number;
  ts: number;
}

export interface ServerLogEntry {
  id: string;
  time: string;
  message: string;
}

export interface WatchPartyEvent {
  type:
    | "watch_party.state"
    | "watch_party.joined"
    | "watch_party.left"
    | "watch_party.closed";
  payload: Record<string, unknown>;
}

export interface AppState {
  // Auth & Profile
  accessToken: string | null;
  refreshToken: string | null;
  user: User | null;
  activeProfile: Profile | null;

  // AMOLED Appearance & Navigation
  accent: string;
  glowIntensity: number;
  railPinned: boolean;
  tvMode: boolean;
  subtitleSettings: SubtitleSettings;

  // Global Overlays
  cmdOpen: boolean;
  player: PlayerLaunchState | null;

  // Live SSE Telemetry
  sseConnected: boolean;
  telemetryHistory: TelemetryPoint[];
  serverLogs: ServerLogEntry[];
  activeScanMessage: string | null;
}

const STORAGE_KEY = "aether.state.v1";

interface PersistedSlice {
  accessToken: string | null;
  refreshToken: string | null;
  user: User | null;
  activeProfile: Profile | null;
  accent: string;
  glowIntensity: number;
  railPinned: boolean;
  tvMode: boolean;
  subtitleSettings: SubtitleSettings;
}

function loadPersisted(): Partial<PersistedSlice> {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    return JSON.parse(raw) as Partial<PersistedSlice>;
  } catch {
    return {};
  }
}

function savePersisted(state: AppState) {
  try {
    const slice: PersistedSlice = {
      accessToken: state.accessToken,
      refreshToken: state.refreshToken,
      user: state.user,
      activeProfile: state.activeProfile,
      accent: state.accent,
      glowIntensity: state.glowIntensity,
      railPinned: state.railPinned,
      tvMode: state.tvMode,
      subtitleSettings: state.subtitleSettings,
    };
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(slice));
  } catch {
    // Ignore storage quota / private mode failures.
  }
}

function syncDocumentTheme(state: AppState) {
  if (typeof document === "undefined") return;
  const root = document.documentElement;
  root.style.setProperty("--aether-accent", state.accent);
  root.style.setProperty(
    "--aether-glow-intensity",
    String(state.glowIntensity),
  );
  root.style.setProperty(
    "--aether-glow-opacity",
    String(Math.max(0, Math.min(1, state.glowIntensity / 100))),
  );
  root.dataset.tvMode = state.tvMode ? "true" : "false";
}

const persisted = typeof window !== "undefined" ? loadPersisted() : {};

export const appStore = new Store<AppState>({
  accessToken: persisted.accessToken ?? null,
  refreshToken: persisted.refreshToken ?? null,
  user: persisted.user ?? null,
  activeProfile: persisted.activeProfile ?? null,
  accent: normalizeAccentColor(persisted.accent),
  glowIntensity: persisted.glowIntensity ?? 75,
  railPinned: persisted.railPinned ?? false,
  tvMode: persisted.tvMode ?? false,
  subtitleSettings: persisted.subtitleSettings ?? { size: 18, bgOpacity: 65 },
  cmdOpen: false,
  player: null,
  sseConnected: false,
  telemetryHistory: [],
  serverLogs: [],
  activeScanMessage: null,
});

// Apply initial theme synchronously before first render and on every state change.
syncDocumentTheme(appStore.state);
appStore.subscribe(() => {
  const s = appStore.state;
  savePersisted(s);
  syncDocumentTheme(s);
});

export function setSession(auth: AuthResponse) {
  appStore.setState((prev) => ({
    ...prev,
    accessToken: auth.accessToken,
    refreshToken: auth.refreshToken,
    user: auth.user,
    activeProfile: auth.activeProfile ?? prev.activeProfile,
    accent: auth.activeProfile?.accentColor
      ? normalizeAccentColor(auth.activeProfile.accentColor)
      : prev.accent,
  }));
}

export function clearSession() {
  appStore.setState((prev) => ({
    ...prev,
    accessToken: null,
    refreshToken: null,
    user: null,
    activeProfile: null,
    player: null,
    sseConnected: false,
  }));
}

export function setUser(user: User) {
  appStore.setState((prev) => ({ ...prev, user }));
}

export function setActiveProfile(profile: Profile) {
  appStore.setState((prev) => ({ ...prev, activeProfile: profile }));
}

export function setSseConnected(sseConnected: boolean) {
  appStore.setState((prev) =>
    prev.sseConnected === sseConnected ? prev : { ...prev, sseConnected },
  );
}

export function appendTelemetryPoint(point: TelemetryPoint) {
  appStore.setState((prev) => ({
    ...prev,
    sseConnected: true,
    telemetryHistory: [...prev.telemetryHistory.slice(-19), point],
  }));
}

export function setActiveScanMessage(activeScanMessage: string | null) {
  appStore.setState((prev) => ({ ...prev, activeScanMessage }));
}

export function setAccent(accent: string) {
  appStore.setState((prev) => ({
    ...prev,
    accent: normalizeAccentColor(accent),
  }));
}

export function setGlowIntensity(val: number) {
  appStore.setState((prev) => ({
    ...prev,
    glowIntensity: Math.max(0, Math.min(100, val)),
  }));
}

export function toggleRailPinned() {
  appStore.setState((prev) => ({ ...prev, railPinned: !prev.railPinned }));
}

export function setRailPinned(pinned: boolean) {
  appStore.setState((prev) => ({ ...prev, railPinned: pinned }));
}

export function setTvMode(enabled: boolean) {
  appStore.setState((prev) => ({ ...prev, tvMode: enabled }));
}

export function setSubtitleSettings(patch: Partial<SubtitleSettings>) {
  appStore.setState((prev) => ({
    ...prev,
    subtitleSettings: { ...prev.subtitleSettings, ...patch },
  }));
}

export function setCmdOpen(open: boolean) {
  appStore.setState((prev) => ({ ...prev, cmdOpen: open }));
}

export function openPlayer(launch: PlayerLaunchState) {
  appStore.setState((prev) => ({ ...prev, player: launch }));
}

export function switchPlayerStream(stream: StreamSource) {
  appStore.setState((prev) =>
    prev.player ? { ...prev, player: { ...prev.player, stream } } : prev,
  );
}

export function closePlayer() {
  appStore.setState((prev) => ({ ...prev, player: null }));
}

export function pushServerLog(message: string) {
  const now = new Date();
  const time = now.toTimeString().slice(0, 8);
  appStore.setState((prev) => ({
    ...prev,
    serverLogs: [
      { id: `${Date.now()}-${Math.random()}`, time, message },
      ...prev.serverLogs,
    ].slice(0, 40),
  }));
}

// Typed Watch Party pub-sub (replaces untyped window CustomEvent bus)
type WatchPartyListener = (event: WatchPartyEvent) => void;
const watchPartyListeners = new Set<WatchPartyListener>();

export function emitWatchPartyEvent(event: WatchPartyEvent) {
  for (const listener of watchPartyListeners) {
    listener(event);
  }
}

export function subscribeWatchParty(listener: WatchPartyListener): () => void {
  watchPartyListeners.add(listener);
  return () => {
    watchPartyListeners.delete(listener);
  };
}
