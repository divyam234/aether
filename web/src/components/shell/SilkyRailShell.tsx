import React, { useState } from "react";
import { useLocation, useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import {
  Bookmark,
  Calendar,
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
import { cn } from "@/lib/cn";
import { appStore, setCmdOpen, toggleRailPinned } from "@/state/store";
import { toSafeCssColor } from "@/styles/color";
import {
  BaseButton,
  Divider,
  ProfileAvatar,
  Sheet,
  Tooltip,
  TooltipProvider,
} from "@/components/ui/primitives";
import { navItemVariants, statusPillVariants } from "@/components/ui/variants";

interface NavItem {
  to: string;
  label: string;
  icon: React.ComponentType<{ className?: string }>;
}

const PRIMARY_NAV: readonly NavItem[] = [
  { to: "/", label: "Home", icon: Compass },
  { to: "/discover", label: "Discover", icon: Sparkles },
  { to: "/calendar", label: "Calendar", icon: Calendar },
  { to: "/movies", label: "Movies", icon: Filmstrip },
  { to: "/tv", label: "TV & Anime", icon: Tv },
  { to: "/library", label: "Library", icon: LayoutCellsLarge },
  { to: "/continue", label: "Continue", icon: Clock },
  { to: "/watchlist", label: "Watchlist", icon: Bookmark },
];

const SECONDARY_NAV: readonly NavItem[] = [
  { to: "/sources", label: "Sources & Add-ons", icon: Server },
  { to: "/server", label: "Server Dashboard", icon: Pulse },
  { to: "/library-mgmt", label: "Library Mgmt", icon: Folder },
  { to: "/settings", label: "Settings", icon: Gear },
];

const MOBILE_DOCK_NAV: readonly NavItem[] = [
  { to: "/", icon: Compass, label: "Home" },
  { to: "/search", icon: Magnifier, label: "Search" },
  { to: "/library", icon: LayoutCellsLarge, label: "Library" },
  { to: "/watchlist", icon: Bookmark, label: "Watchlist" },
];

const MOBILE_MORE_NAV: readonly NavItem[] = [
  { to: "/discover", label: "Discover", icon: Sparkles },
  { to: "/calendar", label: "Calendar", icon: Calendar },
  { to: "/movies", label: "Movies", icon: Filmstrip },
  { to: "/tv", label: "TV & Anime", icon: Tv },
  { to: "/continue", label: "Continue", icon: Clock },
  { to: "/sources", label: "Sources", icon: Server },
  { to: "/server", label: "Server", icon: Pulse },
  { to: "/library-mgmt", label: "Libraries", icon: Folder },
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
  const profileColor = toSafeCssColor(
    activeProfile?.accentColor,
    "var(--color-accent)",
  );
  const initials = profileInitials(profileName);

  const isActive = (to: string) => {
    if (to === "/") return location.pathname === "/";
    return location.pathname === to || location.pathname.startsWith(`${to}/`);
  };

  const expanded = railPinned || tvMode;
  const mobileMoreHasActive = MOBILE_MORE_NAV.some((item) => isActive(item.to));
  const statusStyles = statusPillVariants({
    status: sseConnected ? "online" : "warning",
    fullWidth: true,
  });

  return (
    <TooltipProvider>
      <div className="relative flex w-full h-svh bg-canvas text-ink overflow-hidden">
        {/* DESKTOP & TV 10-FT: FLOATING LEFT SILKY RAIL */}
        <aside
          data-testid="silky-rail"
          data-pinned={railPinned ? "true" : "false"}
          data-expanded={expanded ? "true" : "false"}
          className="hidden md:flex md:fixed md:left-3.5 md:top-3.5 md:bottom-3.5 z-30 p-2.5 rounded-[22px] aether-rail-glass aether-rail border border-line flex-col justify-between overflow-hidden"
        >
          <div className="space-y-3 overflow-y-auto no-scrollbar">
            {/* Top: Logo + Pin + ⌘K Search */}
            <div className="relative flex items-center px-2 pt-1">
              <BaseButton
                type="button"
                onClick={() => void navigate({ to: "/" })}
                className="flex items-center gap-3 whitespace-nowrap aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus rounded-xl"
              >
                <div className="w-7 h-7 rounded-xl bg-accent text-on-accent font-extrabold text-xs flex items-center justify-center shrink-0">
                  A
                </div>
                <span className="aether-rail-label font-bold tracking-[0.2em] text-xs">
                  AETHER
                </span>
              </BaseButton>
              {!tvMode && (
                <Tooltip
                  content={railPinned ? "Unpin rail" : "Pin rail expanded"}
                  side="right"
                >
                  <BaseButton
                    type="button"
                    data-testid="rail-pin-btn"
                    onClick={toggleRailPinned}
                    className={cn(
                      "absolute left-[184px] p-1 rounded-lg text-ink-subtle hover:text-ink hover:bg-surface-hover transition-[color,background-color,opacity,transform] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
                      railPinned ? "opacity-100" : "aether-rail-label",
                    )}
                    aria-label={railPinned ? "Unpin Rail" : "Pin Rail Expanded"}
                  >
                    {railPinned ? (
                      <PinSlash className="w-3.5 h-3.5" />
                    ) : (
                      <Pin className="w-3.5 h-3.5" />
                    )}
                  </BaseButton>
                </Tooltip>
              )}
            </div>

            <BaseButton
              type="button"
              data-testid="rail-search-btn"
              onClick={() => setCmdOpen(true)}
              className="relative overflow-hidden w-full flex items-center gap-3 px-2.5 py-2 rounded-xl bg-canvas/70 border border-line hover:border-line-hover text-ink-muted hover:text-ink whitespace-nowrap transition-[background-color,border-color,color,transform] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus"
            >
              <Magnifier className="w-4 h-4 shrink-0" />
              <span className="aether-rail-label text-xs text-left">
                Search
              </span>
              <span className="aether-rail-label absolute left-[178px] font-mono text-[10px] text-ink-faint">
                ⌘K
              </span>
            </BaseButton>

            {/* Primary Nav */}
            <nav aria-label="Primary navigation" className="space-y-0.5">
              {PRIMARY_NAV.map((item) => {
                const active = isActive(item.to);
                const Icon = item.icon;
                return (
                  <BaseButton
                    key={item.to}
                    type="button"
                    onClick={() => void navigate({ to: item.to })}
                    className={navItemVariants({
                      surface: "rail",
                      active,
                      tvMode,
                    })}
                  >
                    <Icon className="w-4 h-4 shrink-0" />
                    <span className="aether-rail-label">{item.label}</span>
                  </BaseButton>
                );
              })}
            </nav>

            <div className="px-1">
              <Divider />
            </div>

            {/* Secondary Nav */}
            <nav
              aria-label="Server & settings navigation"
              className="space-y-0.5"
            >
              {SECONDARY_NAV.map((item) => {
                const active = isActive(item.to);
                const Icon = item.icon;
                return (
                  <BaseButton
                    key={item.to}
                    type="button"
                    onClick={() => void navigate({ to: item.to })}
                    className={navItemVariants({
                      surface: "rail",
                      active,
                    })}
                  >
                    <Icon className="w-4 h-4 shrink-0" />
                    <span className="aether-rail-label">{item.label}</span>
                  </BaseButton>
                );
              })}
            </nav>
          </div>

          {/* Bottom: Live Server Status + Profile Switcher */}
          <div className="space-y-2 pt-2 border-t border-line">
            <BaseButton
              type="button"
              onClick={() => void navigate({ to: "/server" })}
              className={cn(
                statusStyles.root(),
                "aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
              )}
            >
              <span className={statusStyles.dot()} />
              <span className="aether-rail-label">
                {sseConnected
                  ? `Server Online · ${activeStreamCount} ${activeStreamCount === 1 ? "Stream" : "Streams"}`
                  : "Connecting SSE..."}
              </span>
            </BaseButton>

            <BaseButton
              type="button"
              onClick={() => void navigate({ to: "/profiles" })}
              className="w-full flex items-center gap-3 px-2 py-1.5 rounded-xl hover:bg-surface-hover whitespace-nowrap transition-[background-color,transform] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus"
            >
              <ProfileAvatar
                src={activeProfile?.avatarUrl}
                alt={profileName}
                initials={initials}
                color={profileColor}
                size="sm"
              />
              <div className="aether-rail-label text-left">
                <div className="text-xs font-semibold leading-tight truncate max-w-[140px]">
                  {profileName}
                </div>
                <div className="text-[10px] text-ink-subtle">
                  Switch Profile
                </div>
              </div>
            </BaseButton>
          </div>
        </aside>

        {/* MAIN SCROLLABLE CONTENT AREA */}
        <div
          className={cn(
            "flex-1 flex flex-col min-w-0 min-h-0",
            expanded ? "md:pl-[246px]" : "md:pl-[82px]",
          )}
        >
          {/* Mobile Header */}
          <header className="md:hidden shrink-0 px-4 py-3 flex items-center justify-between bg-canvas/90 backdrop-blur-xl border-b border-line-subtle">
            <BaseButton
              type="button"
              onClick={() => void navigate({ to: "/" })}
              className="flex items-center gap-2 aether-press cursor-pointer"
            >
              <span className="w-6 h-6 rounded-lg bg-accent text-on-accent font-extrabold text-[11px] flex items-center justify-center">
                A
              </span>
              <span className="font-bold tracking-[0.2em] text-xs">AETHER</span>
            </BaseButton>
            <BaseButton
              type="button"
              onClick={() => void navigate({ to: "/profiles" })}
              aria-label="Switch Profile"
              className="aether-press cursor-pointer rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus"
            >
              <ProfileAvatar
                src={activeProfile?.avatarUrl}
                alt={profileName}
                initials={initials}
                color={profileColor}
                size="sm"
              />
            </BaseButton>
          </header>

          <main className="flex-1 overflow-y-auto overflow-x-hidden pb-24 md:pb-0">
            {children}
          </main>
        </div>

        {/* MOBILE: FLOATING BOTTOM CAPSULE DOCK */}
        <div className="md:hidden fixed bottom-[max(0.75rem,env(safe-area-inset-bottom))] inset-x-3 z-30 flex justify-center">
          <nav
            data-testid="mobile-capsule-dock"
            aria-label="Mobile navigation"
            className="w-full p-1.5 rounded-full aether-dock-glass border border-line-strong border-t-line-hover shadow-elevated flex items-center justify-around"
          >
            {MOBILE_DOCK_NAV.map((n) => {
              const Icon = n.icon;
              const active = isActive(n.to);
              return (
                <BaseButton
                  key={n.to}
                  type="button"
                  aria-label={n.label}
                  onClick={() => {
                    void navigate({ to: n.to });
                    setMobileMoreOpen(false);
                  }}
                  className={navItemVariants({ surface: "dock", active })}
                >
                  <Icon className="w-4 h-4" />
                </BaseButton>
              );
            })}
            <BaseButton
              type="button"
              aria-label="More screens"
              onClick={() => setMobileMoreOpen((v) => !v)}
              className={cn(
                navItemVariants({ surface: "dock", active: false }),
                mobileMoreOpen && "bg-surface-active text-ink",
              )}
            >
              <Ellipsis className="w-4 h-4" />
              {mobileMoreHasActive && !mobileMoreOpen && (
                <span className="absolute top-1.5 right-1.5 w-1.5 h-1.5 rounded-full bg-accent" />
              )}
            </BaseButton>
          </nav>
        </div>

        {/* MOBILE MORE SHEET */}
        <Sheet
          open={mobileMoreOpen}
          onOpenChange={setMobileMoreOpen}
          title="More screens"
        >
          <div className="grid grid-cols-2 gap-2">
            {MOBILE_MORE_NAV.map((m) => {
              const Icon = m.icon;
              const active = isActive(m.to);
              return (
                <BaseButton
                  key={m.to}
                  type="button"
                  onClick={() => {
                    void navigate({ to: m.to });
                    setMobileMoreOpen(false);
                  }}
                  className={navItemVariants({ surface: "sheet", active })}
                >
                  <Icon
                    className={cn(
                      "w-3.5 h-3.5",
                      active ? "text-on-accent" : "text-ink-muted",
                    )}
                  />{" "}
                  {m.label}
                </BaseButton>
              );
            })}
          </div>
        </Sheet>
      </div>
    </TooltipProvider>
  );
}
