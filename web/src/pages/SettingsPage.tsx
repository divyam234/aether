import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import {
  ArrowRightFromSquare,
  Gear,
  Shield,
  TrashBin,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";
import {
  getServerOrigin,
  isOxreactDesktop,
  setServerOrigin,
} from "@/api/origin";
import { cn } from "@/lib/cn";
import {
  ACCENT_PRESETS,
  appStore,
  clearSession,
  setAccent,
  setActiveProfile,
  setGlowIntensity,
  setRailPinned,
  setSubtitleSettings,
  setTvMode,
} from "@/state/store";
import {
  Badge,
  BaseButton,
  Button,
  HoldToConfirmButton,
  Input,
  PageHeader,
  SegmentedTabs,
  Slider,
  Surface,
  Switch,
} from "@/components/ui/primitives";

import { ServerDashboardPage } from "@/pages/ServerDashboardPage";

const SETTINGS_TABS = [
  { value: "preferences", label: "Preferences" },
  { value: "server", label: "Server Status" },
] as const;

export function SettingsPage() {
  const [settingsTab, setSettingsTab] = useState<"preferences" | "server">(
    "preferences",
  );
  const queryClient = useQueryClient();
  const accent = useStore(appStore, (s) => s.accent);
  const glowIntensity = useStore(appStore, (s) => s.glowIntensity);
  const railPinned = useStore(appStore, (s) => s.railPinned);
  const tvMode = useStore(appStore, (s) => s.tvMode);
  const subtitleSettings = useStore(appStore, (s) => s.subtitleSettings);
  const user = useStore(appStore, (s) => s.user);
  const activeProfile = useStore(appStore, (s) => s.activeProfile);
  const refreshToken = useStore(appStore, (s) => s.refreshToken);

  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const desktopMode = isOxreactDesktop();
  const [serverDraft, setServerDraft] = useState(() => getServerOrigin());

  const { data: users = [] } = useQuery({
    queryKey: ["users"],
    queryFn: async () => {
      const { data } = await api.GET("/users");
      return data?.items ?? [];
    },
    enabled: user?.role === "admin",
  });

  const saveProfilePrefs = useMutation({
    mutationFn: async (patch: {
      accentColor?: string;
      autoSkipIntro?: boolean;
      autoSkipCredits?: boolean;
      autoPlayNext?: boolean;
      directPlayOnly?: boolean;
    }) => {
      if (!activeProfile) return;
      const cur = activeProfile.preferences ?? {
        autoSkipIntro: true,
        autoSkipCredits: false,
        autoPlayNext: true,
        directPlayOnly: false,
      };
      const { data, error } = await api.PATCH("/profiles/{profileId}", {
        params: { path: { profileId: activeProfile.id } },
        body: {
          accentColor: patch.accentColor ?? activeProfile.accentColor,
          preferences: {
            ...cur,
            autoSkipIntro: patch.autoSkipIntro ?? cur.autoSkipIntro,
            autoSkipCredits: patch.autoSkipCredits ?? cur.autoSkipCredits,
            autoPlayNext: patch.autoPlayNext ?? cur.autoPlayNext,
            directPlayOnly: patch.directPlayOnly ?? cur.directPlayOnly,
          },
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      setActiveProfile(data);
    },
    onSuccess: () => toast.success("Preferences saved"),
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const changePassword = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST("/auth/password", {
        body: { currentPassword, newPassword },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Password updated");
      setCurrentPassword("");
      setNewPassword("");
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const updateUserRole = useMutation({
    mutationFn: async ({
      userId,
      role,
    }: {
      userId: string;
      role: "admin" | "member";
    }) => {
      const { error } = await api.PATCH("/users/{userId}/role", {
        params: { path: { userId } },
        body: { role },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("User role updated");
      void queryClient.invalidateQueries({ queryKey: ["users"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const deleteUser = useMutation({
    mutationFn: async (userId: string) => {
      const { error } = await api.DELETE("/users/{userId}", {
        params: { path: { userId } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("User removed");
      void queryClient.invalidateQueries({ queryKey: ["users"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const handleLogout = async () => {
    if (refreshToken) {
      await api.POST("/auth/logout", { body: { refreshToken } });
    }
    clearSession();
    queryClient.clear();
    toast.success("Signed out");
  };

  const prefs = activeProfile?.preferences ?? {
    autoSkipIntro: true,
    autoSkipCredits: false,
    autoPlayNext: true,
    directPlayOnly: false,
  };

  if (settingsTab === "server") {
    return (
      <div className="space-y-2">
        <div className="px-6 sm:px-10 pt-6 sm:pt-10">
          <SegmentedTabs
            items={SETTINGS_TABS}
            value={settingsTab}
            onChange={setSettingsTab}
            size="md"
          />
        </div>
        <ServerDashboardPage />
      </div>
    );
  }

  return (
    <div className="p-6 sm:p-10 space-y-8 max-w-4xl">
      <SegmentedTabs
        items={SETTINGS_TABS}
        value={settingsTab}
        onChange={setSettingsTab}
        size="md"
      />
      <PageHeader
        icon={Gear}
        title="Settings"
        subtitle="Appearance, playback preferences, subtitle styling, and account security"
        actions={
          <Button
            variant="danger"
            size="sm"
            onClick={() => void handleLogout()}
          >
            <ArrowRightFromSquare className="w-4 h-4" /> Sign Out
          </Button>
        }
      />

      {desktopMode && (
        <Surface variant="card" radius="3xl" padding="lg" className="space-y-4">
          <div className="flex items-center justify-between gap-3">
            <div>
              <h2 className="text-sm font-semibold">Server Connection</h2>
              <p className="text-xs text-ink-muted mt-0.5">
                Active AETHER server origin for this desktop client
              </p>
            </div>
            <Badge tone="neutral" shape="pill" mono>
              {getServerOrigin()}
            </Badge>
          </div>
          <div className="flex flex-col sm:flex-row gap-2.5">
            <Input
              aria-label="Server URL"
              data-testid="settings-server-url"
              value={serverDraft}
              onChange={(e) => setServerDraft(e.target.value)}
              placeholder="http://127.0.0.1:8096"
              className="flex-1"
            />
            <Button
              variant="subtle"
              size="sm"
              onClick={() => {
                const saved = setServerOrigin(serverDraft);
                if (!saved) {
                  toast.error(
                    "Server URL must be an HTTP(S) origin, e.g. http://127.0.0.1:8096",
                  );
                  return;
                }
                setServerDraft(saved);
                clearSession();
                queryClient.clear();
                toast.success(`Switched server to ${saved}`);
              }}
            >
              Switch Server
            </Button>
          </div>
        </Surface>
      )}

      {/* APPEARANCE */}
      <Surface variant="card" radius="3xl" padding="lg" className="space-y-6">
        <h2 className="text-sm font-semibold">Appearance &amp; Navigation</h2>

        <div className="space-y-2">
          <div className="text-xs text-ink-muted">Accent Color</div>
          <div className="flex flex-wrap gap-2.5">
            {ACCENT_PRESETS.map((preset) => (
              <BaseButton
                key={preset.id}
                type="button"
                data-testid={`accent-preset-${preset.id}`}
                onClick={() => {
                  setAccent(preset.value);
                  if (activeProfile)
                    saveProfilePrefs.mutate({ accentColor: preset.value });
                }}
                className={cn(
                  "px-3.5 py-2 rounded-full bg-canvas border flex items-center gap-2 text-xs transition-[border-color,color,transform] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
                  accent === preset.value
                    ? "border-focus text-ink"
                    : "border-line text-ink-muted hover:text-ink",
                )}
              >
                <span
                  style={{ backgroundColor: preset.value }}
                  className="w-3.5 h-3.5 rounded-full shrink-0"
                />
                {preset.name}
              </BaseButton>
            ))}
          </div>
        </div>

        <div className="space-y-1">
          <div className="flex items-center justify-between text-xs">
            <span className="text-ink-secondary">
              Poster Underglow Intensity
            </span>
            <span className="font-mono tabular-nums text-ink-muted min-w-[4ch] text-right">
              {glowIntensity}%
            </span>
          </div>
          <Slider
            value={glowIntensity}
            min={0}
            max={100}
            ariaLabel="Poster Underglow Intensity"
            onValueChange={setGlowIntensity}
          />
        </div>

        <div className="flex items-center justify-between pt-2 border-t border-line-subtle">
          <div>
            <div className="text-xs font-medium">Pin Silky Rail Expanded</div>
            <div className="text-[11px] text-ink-subtle">
              Keep the floating navigation rail open at 232px instead of
              auto-collapsing
            </div>
          </div>
          <Switch
            checked={railPinned}
            onCheckedChange={setRailPinned}
            ariaLabel="Pin Silky Rail"
          />
        </div>

        <div className="flex items-center justify-between pt-2 border-t border-line-subtle">
          <div>
            <div className="text-xs font-medium">10-Foot TV Focus Mode</div>
            <div className="text-[11px] text-ink-subtle">
              Enlarges focus rings and keeps navigation rail expanded for D-pad
              / remote control
            </div>
          </div>
          <Switch
            checked={tvMode}
            onCheckedChange={setTvMode}
            ariaLabel="TV Mode"
          />
        </div>
      </Surface>

      {/* PLAYBACK PREFERENCES */}
      <Surface variant="card" radius="3xl" padding="lg" className="space-y-4">
        <h2 className="text-sm font-semibold">Playback Preferences</h2>
        {(
          [
            {
              key: "autoSkipIntro",
              label: "Auto-Skip Intro Segments",
              desc: "Automatically jump past detected opening credits",
              val: prefs.autoSkipIntro,
            },
            {
              key: "autoSkipCredits",
              label: "Auto-Skip End Credits",
              desc: "Jump directly to Next Up when credits begin",
              val: prefs.autoSkipCredits,
            },
            {
              key: "autoPlayNext",
              label: "Auto-Play Next Episode",
              desc: "Start the next episode automatically when playback ends",
              val: prefs.autoPlayNext,
            },
            {
              key: "directPlayOnly",
              label: "Prefer Direct Play Only",
              desc: "Avoid server-side HLS transcoding whenever codec is supported",
              val: prefs.directPlayOnly,
            },
          ] as const
        ).map((item) => (
          <div
            key={item.key}
            className="flex items-center justify-between py-2 border-b last:border-b-0 border-line-subtle"
          >
            <div>
              <div className="text-xs font-medium">{item.label}</div>
              <div className="text-[11px] text-ink-subtle">{item.desc}</div>
            </div>
            <Switch
              checked={item.val}
              ariaLabel={item.label}
              onCheckedChange={(checked) =>
                saveProfilePrefs.mutate({ [item.key]: checked })
              }
            />
          </div>
        ))}
      </Surface>

      {/* SUBTITLES LIVE PREVIEW */}
      <Surface variant="card" radius="3xl" padding="lg" className="space-y-4">
        <h2 className="text-sm font-semibold">Subtitles Appearance</h2>
        <div className="aether-subtitle-preview relative overflow-hidden h-[128px] px-6 py-4 rounded-2xl border border-line flex items-end justify-center">
          <span
            style={{
              fontSize: `${subtitleSettings.size}px`,
              backgroundColor: `oklch(0 0 0 / ${(subtitleSettings.bgOpacity / 100).toFixed(2)})`,
            }}
            className="px-3 py-1 rounded-lg text-ink font-medium text-center"
          >
            &ldquo;The spice must flow.&rdquo;
          </span>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <div className="flex justify-between text-xs mb-1">
              <span className="text-ink-muted">Font Size</span>
              <span className="font-mono tabular-nums text-ink-subtle min-w-[4ch] text-right">
                {subtitleSettings.size}px
              </span>
            </div>
            <Slider
              value={subtitleSettings.size}
              min={12}
              max={32}
              ariaLabel="Subtitle Font Size"
              onValueChange={(size) => setSubtitleSettings({ size })}
            />
          </div>
          <div>
            <div className="flex justify-between text-xs mb-1">
              <span className="text-ink-muted">Backdrop Opacity</span>
              <span className="font-mono tabular-nums text-ink-subtle min-w-[4ch] text-right">
                {subtitleSettings.bgOpacity}%
              </span>
            </div>
            <Slider
              value={subtitleSettings.bgOpacity}
              min={0}
              max={100}
              ariaLabel="Subtitle Backdrop Opacity"
              onValueChange={(bgOpacity) => setSubtitleSettings({ bgOpacity })}
            />
          </div>
        </div>
      </Surface>

      {/* ACCOUNT & PASSWORD */}
      <Surface variant="card" radius="3xl" padding="lg" className="space-y-4">
        <h2 className="text-sm font-semibold">Account Security</h2>
        <div className="font-mono text-xs text-ink-muted">
          Signed in as <span className="text-ink">{user?.username}</span> (
          {user?.email}) · Role:{" "}
          <span className="uppercase text-success">{user?.role}</span>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Input
            type="password"
            value={currentPassword}
            onChange={(e) => setCurrentPassword(e.target.value)}
            placeholder="Current password"
          />
          <Input
            type="password"
            value={newPassword}
            onChange={(e) => setNewPassword(e.target.value)}
            placeholder="New password (8+ chars)"
          />
        </div>
        <Button
          variant="glass"
          size="sm"
          disabled={
            !currentPassword ||
            newPassword.length < 8 ||
            changePassword.isPending
          }
          onClick={() => changePassword.mutate()}
        >
          Update Password
        </Button>
      </Surface>

      {/* ADMIN USERS */}
      {user?.role === "admin" && users.length > 0 && (
        <Surface variant="card" radius="3xl" padding="lg" className="space-y-3">
          <div className="flex items-center gap-2">
            <Shield className="w-4 h-4 text-success" />
            <h2 className="text-sm font-semibold">Server Users</h2>
          </div>
          <div className="space-y-2">
            {users.map((u) => (
              <Surface
                key={u.id}
                variant="inset"
                radius="xl"
                padding="none"
                className="p-3 flex items-center justify-between text-xs"
              >
                <div>
                  <span className="font-semibold">{u.username}</span>
                  <span className="text-ink-subtle ml-2">{u.email}</span>
                </div>
                <div className="flex items-center gap-2">
                  <Badge tone="neutral" shape="tag" mono className="uppercase">
                    {u.role}
                  </Badge>
                  {u.id !== user.id && (
                    <>
                      <Button
                        variant="ghost"
                        size="xs"
                        onClick={() =>
                          updateUserRole.mutate({
                            userId: u.id,
                            role: u.role === "admin" ? "member" : "admin",
                          })
                        }
                      >
                        Make {u.role === "admin" ? "Member" : "Admin"}
                      </Button>
                      <HoldToConfirmButton
                        ariaLabel={`Delete ${u.username}`}
                        disabled={deleteUser.isPending}
                        onConfirm={() => deleteUser.mutate(u.id)}
                        hint="Hold to delete user"
                      >
                        <TrashBin className="w-3.5 h-3.5" />
                      </HoldToConfirmButton>
                    </>
                  )}
                </div>
              </Surface>
            ))}
          </div>
        </Surface>
      )}
    </div>
  );
}
