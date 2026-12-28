import { Store } from "@tanstack/react-store";
import type {
  AuthResponse,
  Episode,
  MediaItem,
  Profile,
  StreamSource,
  User,
} from "@/api/client";

export const ACCENT_PRESETS = [
  { name: "Pure White", hex: "#FFFFFF" },
  { name: "Ice Cyan", hex: "#38BDF8" },
  { name: "Amber Gold", hex: "#F59E0B" },
  { name: "Emerald", hex: "#10B981" },
  { name: "Crimson", hex: "#F43F5E" },
] as const;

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

const persisted = typeof window !== "undefined" ? loadPersisted() : {};

export const appStore = new Store<AppState>({
  accessToken: persisted.accessToken ?? null,
  refreshToken: persisted.refreshToken ?? null,
  user: persisted.user ?? null,
  activeProfile: persisted.activeProfile ?? null,
  accent: persisted.accent ?? "#FFFFFF",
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

appStore.subscribe(() => {
  const s = appStore.state;
  savePersisted(s);
  if (typeof document !== "undefined") {
    document.documentElement.style.setProperty("--aether-accent", s.accent);
    document.documentElement.style.setProperty(
      "--aether-glow-intensity",
      String(s.glowIntensity),
    );
    document.documentElement.dataset.tvMode = s.tvMode ? "true" : "false";
  }
});

export function setSession(auth: AuthResponse) {
  appStore.setState((prev) => ({
    ...prev,
    accessToken: auth.accessToken,
    refreshToken: auth.refreshToken,
    user: auth.user,
    activeProfile: auth.activeProfile ?? prev.activeProfile,
    accent: auth.activeProfile?.accentColor || prev.accent,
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

export function setAccent(hex: string) {
  appStore.setState((prev) => ({ ...prev, accent: hex }));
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
