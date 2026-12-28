import React, { useState } from "react";
import { useLocation, useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { AnimatePresence, motion } from "motion/react";
import {
  Bookmark,
  Clock,
  Compass,
  Ellipsis,
  Filmstrip,
  Folder,
  Gear,
  LayoutCellsLarge,
  Magnifier,
  Pin,
  PinSlash,
  Pulse,
  Server,
  Sparkles,
  Tv,
} from "@gravity-ui/icons";
import { api } from "@/api/client";
import { appStore, setCmdOpen, toggleRailPinned } from "@/state/store";

interface NavItem {
  to: string;
  label: string;
  icon: React.ComponentType<{ className?: string }>;
}

const PRIMARY_NAV: NavItem[] = [
  { to: "/", label: "Home", icon: Compass },
  { to: "/discover", label: "Discover", icon: Sparkles },
  { to: "/movies", label: "Movies", icon: Filmstrip },
  { to: "/tv", label: "TV & Anime", icon: Tv },
  { to: "/library", label: "Library", icon: LayoutCellsLarge },
  { to: "/continue", label: "Continue", icon: Clock },
  { to: "/watchlist", label: "Watchlist", icon: Bookmark },
];

const SECONDARY_NAV: NavItem[] = [
  { to: "/sources", label: "Sources & Add-ons", icon: Server },
  { to: "/server", label: "Server Dashboard", icon: Pulse },
  { to: "/library-mgmt", label: "Library Mgmt", icon: Folder },
  { to: "/settings", label: "Settings", icon: Gear },
];

function profileInitials(name?: string | null): string {
  if (!name) return "AE";
  return name
    .trim()
    .split(/\s+/)
    .map((part) => part[0])
    .join("")
    .toUpperCase()
    .slice(0, 2);
}

export function SilkyRailShell({ children }: { children: React.ReactNode }) {
  const navigate = useNavigate();
  const location = useLocation();
  const [mobileMoreOpen, setMobileMoreOpen] = useState(false);

  const accent = useStore(appStore, (s) => s.accent);
  const railPinned = useStore(appStore, (s) => s.railPinned);
  const tvMode = useStore(appStore, (s) => s.tvMode);
  const activeProfile = useStore(appStore, (s) => s.activeProfile);
  const user = useStore(appStore, (s) => s.user);
  const sseConnected = useStore(appStore, (s) => s.sseConnected);

  const { data: telemetry } = useQuery({
    queryKey: ["server", "telemetry"],
    queryFn: async () => {
      const { data } = await api.GET("/server/telemetry");
      return data ?? null;
    },
    staleTime: 10_000,
    enabled: !!user,
  });

  const activeStreamCount = telemetry?.activeStreams?.length ?? 0;
  const profileName = activeProfile?.name || user?.username || "Profile";
  const profileColor = activeProfile?.accentColor || accent;
  const initials = profileInitials(profileName);

  const isActive = (to: string) => {
    if (to === "/") return location.pathname === "/";
    return location.pathname === to || location.pathname.startsWith(`${to}/`);
  };

  const expanded = railPinned || tvMode;

  return (
    <div className="relative flex w-full h-screen bg-black text-white overflow-hidden">
      {/* DESKTOP & TV 10-FT: FLOATING LEFT SILKY RAIL */}
      <aside
        data-testid="silky-rail"
        data-pinned={railPinned ? "true" : "false"}
        className={`hidden md:flex z-30 my-3.5 ml-3.5 p-2.5 rounded-[22px] aether-rail-glass border border-white/[0.09] flex-col justify-between transition-all duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] group/rail overflow-hidden shrink-0 ${
          expanded ? "w-[232px]" : "w-[68px] hover:w-[232px]"
        }`}
      >
        <div className="space-y-3 overflow-y-auto no-scrollbar">
          {/* Top: Logo + Pin + ⌘K Search */}
          <div className="flex items-center justify-between px-2 pt-1">
            <button
              type="button"
              onClick={() => void navigate({ to: "/" })}
              className="flex items-center gap-3 whitespace-nowrap cursor-pointer"
            >
              <div
                style={{ backgroundColor: accent }}
                className="w-7 h-7 rounded-xl text-black font-extrabold text-xs flex items-center justify-center shrink-0"
              >
                A
              </div>
              <span
                className={`font-bold tracking-[0.2em] text-xs transition-opacity duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] ${
                  expanded
                    ? "opacity-100"
                    : "opacity-0 group-hover/rail:opacity-100"
                }`}
              >
                AETHER
              </span>
            </button>
            {!tvMode && (
              <button
                type="button"
                data-testid="rail-pin-btn"
                onClick={toggleRailPinned}
                className={`p-1 rounded-lg text-white/40 hover:text-white transition-opacity duration-300 cursor-pointer ${
                  railPinned
                    ? "opacity-100"
                    : "opacity-0 group-hover/rail:opacity-100"
                }`}
                title={railPinned ? "Unpin Rail" : "Pin Rail Expanded"}
                aria-label={railPinned ? "Unpin Rail" : "Pin Rail Expanded"}
              >
                {railPinned ? (
                  <PinSlash className="w-3.5 h-3.5" />
                ) : (
                  <Pin className="w-3.5 h-3.5" />
                )}
              </button>
            )}
          </div>

          <button
            type="button"
            data-testid="rail-search-btn"
            onClick={() => setCmdOpen(true)}
            className="w-full flex items-center gap-3 px-2.5 py-2 rounded-xl bg-black/70 border border-white/[0.1] hover:border-white/30 text-white/60 hover:text-white whitespace-nowrap transition-all cursor-pointer"
          >
            <Magnifier className="w-4 h-4 shrink-0" />
            <span
              className={`text-xs flex-1 text-left transition-opacity duration-300 ${
                expanded
                  ? "opacity-100"
                  : "opacity-0 group-hover/rail:opacity-100"
              }`}
            >
              Search
            </span>
            <span
              className={`font-mono text-[10px] text-white/35 transition-opacity duration-300 ${
                expanded
                  ? "opacity-100"
                  : "opacity-0 group-hover/rail:opacity-100"
              }`}
            >
              ⌘K
            </span>
          </button>

          {/* Primary Nav */}
          <nav aria-label="Primary navigation" className="space-y-0.5">
            {PRIMARY_NAV.map((item) => {
              const active = isActive(item.to);
              const Icon = item.icon;
              return (
                <button
                  key={item.to}
                  type="button"
                  onClick={() => void navigate({ to: item.to })}
                  style={
                    active
                      ? { backgroundColor: accent, color: "#000000" }
                      : undefined
                  }
                  className={`w-full flex items-center gap-3.5 px-2.5 py-2 rounded-xl text-xs font-medium whitespace-nowrap transition-all duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] cursor-pointer ${
                    active
                      ? "font-semibold shadow-[0_0_20px_rgba(255,255,255,0.2)]"
                      : "text-white/55 hover:text-white hover:bg-white/[0.06]"
                  } ${tvMode ? "focus:ring-2 focus:ring-white focus:outline-none py-2.5" : ""}`}
                >
                  <Icon className="w-4 h-4 shrink-0" />
                  <span
                    className={`transition-opacity duration-300 ${
                      expanded
                        ? "opacity-100"
                        : "opacity-0 group-hover/rail:opacity-100"
                    }`}
                  >
                    {item.label}
                  </span>
                </button>
              );
            })}
          </nav>

          <div className="h-[1px] bg-white/[0.08] mx-1" />

          {/* Secondary Nav */}
          <nav
            aria-label="Server & settings navigation"
            className="space-y-0.5"
          >
            {SECONDARY_NAV.map((item) => {
              const active = isActive(item.to);
              const Icon = item.icon;
              return (
                <button
                  key={item.to}
                  type="button"
                  onClick={() => void navigate({ to: item.to })}
                  style={
                    active
                      ? { backgroundColor: accent, color: "#000000" }
                      : undefined
                  }
                  className={`w-full flex items-center gap-3.5 px-2.5 py-2 rounded-xl text-xs font-medium whitespace-nowrap transition-all duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] cursor-pointer ${
                    active
                      ? "font-semibold"
                      : "text-white/50 hover:text-white hover:bg-white/[0.06]"
                  }`}
                >
                  <Icon className="w-4 h-4 shrink-0" />
                  <span
                    className={`transition-opacity duration-300 ${
                      expanded
                        ? "opacity-100"
                        : "opacity-0 group-hover/rail:opacity-100"
                    }`}
                  >
                    {item.label}
                  </span>
                </button>
              );
            })}
          </nav>
        </div>

        {/* Bottom: Live Server Status + Profile Switcher */}
        <div className="space-y-2 pt-2 border-t border-white/[0.08]">
          <button
            type="button"
            onClick={() => void navigate({ to: "/server" })}
            className={`w-full flex items-center gap-3 px-2.5 py-2 rounded-xl border whitespace-nowrap cursor-pointer transition-colors ${
              sseConnected
                ? "bg-emerald-500/10 border-emerald-400/20 text-emerald-400"
                : "bg-amber-500/10 border-amber-400/20 text-amber-300"
            }`}
          >
            <span
              className={`w-2 h-2 rounded-full shrink-0 ml-1 ${
                sseConnected ? "bg-emerald-400 animate-pulse" : "bg-amber-400"
              }`}
            />
            <span
              className={`font-mono text-[10px] transition-opacity duration-300 ${
                expanded
                  ? "opacity-100"
                  : "opacity-0 group-hover/rail:opacity-100"
              }`}
            >
              {sseConnected
                ? `Server Online · ${activeStreamCount} ${activeStreamCount === 1 ? "Stream" : "Streams"}`
                : "Connecting SSE..."}
            </span>
          </button>

          <button
            type="button"
            onClick={() => void navigate({ to: "/profiles" })}
            className="w-full flex items-center gap-3 px-2 py-1.5 rounded-xl hover:bg-white/[0.06] whitespace-nowrap cursor-pointer transition-colors"
          >
            <div
              style={{ borderColor: profileColor, color: profileColor }}
              className="w-7 h-7 rounded-full bg-black border font-bold text-[10px] flex items-center justify-center shrink-0"
            >
              {initials}
            </div>
            <div
              className={`text-left transition-opacity duration-300 ${
                expanded
                  ? "opacity-100"
                  : "opacity-0 group-hover/rail:opacity-100"
              }`}
            >
              <div className="text-xs font-semibold leading-tight truncate max-w-[140px]">
                {profileName}
              </div>
              <div className="text-[10px] text-white/45">Switch Profile</div>
            </div>
          </button>
        </div>
      </aside>

      {/* MAIN SCROLLABLE CONTENT AREA */}
      <div className="flex-1 flex flex-col min-w-0 min-h-0">
        {/* Mobile Header */}
        <header className="md:hidden shrink-0 px-4 py-3 flex items-center justify-between bg-black/90 backdrop-blur-xl border-b border-white/[0.06]">
          <button
            type="button"
            onClick={() => void navigate({ to: "/" })}
            className="flex items-center gap-2"
          >
            <span
              style={{ backgroundColor: accent }}
              className="w-6 h-6 rounded-lg text-black font-extrabold text-[11px] flex items-center justify-center"
            >
              A
            </span>
            <span className="font-bold tracking-[0.2em] text-xs">AETHER</span>
          </button>
          <button
            type="button"
            onClick={() => void navigate({ to: "/profiles" })}
            style={{ borderColor: profileColor, color: profileColor }}
            className="w-7 h-7 rounded-full border text-[10px] font-bold flex items-center justify-center"
          >
            {initials}
          </button>
        </header>

        <main className="flex-1 overflow-y-auto overflow-x-hidden pb-24 md:pb-0">
          {children}
        </main>
      </div>

      {/* MOBILE OLED: FLOATING AMOLED BOTTOM CAPSULE DOCK */}
      <div className="md:hidden fixed bottom-3 inset-x-3 z-30 flex justify-center">
        <nav
          data-testid="mobile-capsule-dock"
          aria-label="Mobile navigation"
          className="w-full p-1.5 rounded-full aether-dock-glass border border-white/[0.14] border-t-white/[0.24] shadow-2xl flex items-center justify-around"
        >
          {[
            { to: "/", icon: Compass, label: "Home" },
            { to: "/search", icon: Magnifier, label: "Search" },
            { to: "/library", icon: LayoutCellsLarge, label: "Library" },
            { to: "/watchlist", icon: Bookmark, label: "Watchlist" },
          ].map((n) => {
            const Icon = n.icon;
            const active = isActive(n.to);
            return (
              <button
                key={n.to}
                type="button"
                aria-label={n.label}
                onClick={() => {
                  void navigate({ to: n.to });
                  setMobileMoreOpen(false);
                }}
                style={
                  active
                    ? { backgroundColor: accent, color: "#000000" }
                    : undefined
                }
                className={`p-2.5 rounded-full transition-all duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] ${
                  active ? "" : "text-white/55"
                }`}
              >
                <Icon className="w-4 h-4" />
              </button>
            );
          })}
          <button
            type="button"
            aria-label="More screens"
            onClick={() => setMobileMoreOpen((v) => !v)}
            className={`p-2.5 rounded-full transition-colors ${
              mobileMoreOpen ? "bg-white/15 text-white" : "text-white/55"
            }`}
          >
            <Ellipsis className="w-4 h-4" />
          </button>
        </nav>
      </div>

      <AnimatePresence>
        {mobileMoreOpen && (
          <motion.div
            initial={{ opacity: 0, y: 12, scale: 0.97 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: 10, scale: 0.97 }}
            transition={{ duration: 0.24, ease: [0.22, 1, 0.36, 1] }}
            className="md:hidden fixed inset-x-3 bottom-20 z-30 p-3 rounded-3xl bg-[#09090B]/95 backdrop-blur-2xl border border-white/[0.15] grid grid-cols-2 gap-2 shadow-2xl"
          >
            {[
              { to: "/discover", label: "Discover", icon: Sparkles },
              { to: "/movies", label: "Movies", icon: Filmstrip },
              { to: "/tv", label: "TV & Anime", icon: Tv },
              { to: "/continue", label: "Continue", icon: Clock },
              { to: "/sources", label: "Sources", icon: Server },
              { to: "/server", label: "Server", icon: Pulse },
              { to: "/library-mgmt", label: "Libraries", icon: Folder },
              { to: "/settings", label: "Settings", icon: Gear },
            ].map((m) => {
              const Icon = m.icon;
              return (
                <button
                  key={m.to}
                  type="button"
                  onClick={() => {
                    void navigate({ to: m.to });
                    setMobileMoreOpen(false);
                  }}
                  className="p-3 rounded-2xl bg-black border border-white/[0.08] flex items-center gap-2 text-xs font-medium"
                >
                  <Icon className="w-3.5 h-3.5 text-white/65" /> {m.label}
                </button>
              );
            })}
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}
