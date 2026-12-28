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
  ACCENT_PRESETS,
  appStore,
  clearSession,
  setAccent,
  setGlowIntensity,
  setRailPinned,
  setSubtitleSettings,
  setTvMode,
} from "@/state/store";
import {
  AmoledSlider,
  AmoledSwitch,
  Button,
  Input,
} from "@/components/ui/primitives";

export function SettingsPage() {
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
      appStore.setState((prev) => ({ ...prev, activeProfile: data }));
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

  return (
    <div className="p-6 sm:p-10 space-y-8 max-w-4xl">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
            <Gear className="w-5 h-5" style={{ color: accent }} /> Settings
          </h1>
          <p className="text-xs text-white/45 mt-1">
            AMOLED appearance, playback preferences, subtitle styling, and
            account security
          </p>
        </div>
        <Button variant="danger" size="sm" onClick={() => void handleLogout()}>
          <ArrowRightFromSquare className="w-4 h-4" /> Sign Out
        </Button>
      </div>

      {/* AMOLED APPEARANCE */}
      <section className="p-6 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-6">
        <h2 className="text-sm font-semibold">
          AMOLED Appearance &amp; Navigation
        </h2>

        <div className="space-y-2">
          <div className="text-xs text-white/60">Accent Color</div>
          <div className="flex flex-wrap gap-2.5">
            {ACCENT_PRESETS.map((preset) => (
              <button
                key={preset.hex}
                type="button"
                data-testid={`accent-preset-${preset.name.toLowerCase().replace(/\s+/g, "-")}`}
                onClick={() => {
                  setAccent(preset.hex);
                  if (activeProfile)
                    saveProfilePrefs.mutate({ accentColor: preset.hex });
                }}
                className={`px-3.5 py-2 rounded-full bg-black border flex items-center gap-2 text-xs cursor-pointer transition-all ${
                  accent === preset.hex
                    ? "border-white text-white"
                    : "border-white/[0.1] text-white/60"
                }`}
              >
                <span
                  style={{ backgroundColor: preset.hex }}
                  className="w-3.5 h-3.5 rounded-full shrink-0"
                />
                {preset.name}
              </button>
            ))}
          </div>
        </div>

        <div className="space-y-1">
          <div className="flex items-center justify-between text-xs">
            <span className="text-white/75">Poster Underglow Intensity</span>
            <span className="font-mono text-white/55">{glowIntensity}%</span>
          </div>
          <AmoledSlider
            value={glowIntensity}
            min={0}
            max={100}
            accent={accent}
            ariaLabel="Poster Underglow Intensity"
            onValueChange={setGlowIntensity}
          />
        </div>

        <div className="flex items-center justify-between pt-2 border-t border-white/[0.06]">
          <div>
            <div className="text-xs font-medium">Pin Silky Rail Expanded</div>
            <div className="text-[11px] text-white/45">
              Keep the floating navigation rail open at 232px instead of
              auto-collapsing
            </div>
          </div>
          <AmoledSwitch
            checked={railPinned}
            onCheckedChange={setRailPinned}
            ariaLabel="Pin Silky Rail"
          />
        </div>

        <div className="flex items-center justify-between pt-2 border-t border-white/[0.06]">
          <div>
            <div className="text-xs font-medium">10-Foot TV Focus Mode</div>
            <div className="text-[11px] text-white/45">
              Enlarges focus rings and keeps navigation rail expanded for D-pad
              / remote control
            </div>
          </div>
          <AmoledSwitch
            checked={tvMode}
            onCheckedChange={setTvMode}
            ariaLabel="TV Mode"
          />
        </div>
      </section>

      {/* PLAYBACK PREFERENCES */}
      <section className="p-6 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-4">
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
            className="flex items-center justify-between py-2 border-b last:border-b-0 border-white/[0.06]"
          >
            <div>
              <div className="text-xs font-medium">{item.label}</div>
              <div className="text-[11px] text-white/45">{item.desc}</div>
            </div>
            <AmoledSwitch
              checked={item.val}
              ariaLabel={item.label}
              onCheckedChange={(checked) =>
                saveProfilePrefs.mutate({ [item.key]: checked })
              }
            />
          </div>
        ))}
      </section>

      {/* SUBTITLES LIVE PREVIEW */}
      <section className="p-6 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-4">
        <h2 className="text-sm font-semibold">Subtitles Appearance</h2>
        <div className="p-6 rounded-2xl bg-black border border-white/[0.08] flex items-center justify-center">
          <span
            style={{
              fontSize: `${subtitleSettings.size}px`,
              backgroundColor: `rgba(0, 0, 0, ${subtitleSettings.bgOpacity / 100})`,
            }}
            className="px-3 py-1 rounded-lg text-white font-medium"
          >
            &ldquo;The spice must flow.&rdquo;
          </span>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <div className="flex justify-between text-xs mb-1">
              <span className="text-white/65">Font Size</span>
              <span className="font-mono text-white/50">
                {subtitleSettings.size}px
              </span>
            </div>
            <AmoledSlider
              value={subtitleSettings.size}
              min={12}
              max={32}
              accent={accent}
              ariaLabel="Subtitle Font Size"
              onValueChange={(size) => setSubtitleSettings({ size })}
            />
          </div>
          <div>
            <div className="flex justify-between text-xs mb-1">
              <span className="text-white/65">Backdrop Opacity</span>
              <span className="font-mono text-white/50">
                {subtitleSettings.bgOpacity}%
              </span>
            </div>
            <AmoledSlider
              value={subtitleSettings.bgOpacity}
              min={0}
              max={100}
              accent={accent}
              ariaLabel="Subtitle Backdrop Opacity"
              onValueChange={(bgOpacity) => setSubtitleSettings({ bgOpacity })}
            />
          </div>
        </div>
      </section>

      {/* ACCOUNT & PASSWORD */}
      <section className="p-6 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-4">
        <h2 className="text-sm font-semibold">Account Security</h2>
        <div className="font-mono text-xs text-white/55">
          Signed in as <span className="text-white">{user?.username}</span> (
          {user?.email}) · Role:{" "}
          <span className="uppercase text-emerald-400">{user?.role}</span>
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
      </section>

      {/* ADMIN USERS */}
      {user?.role === "admin" && users.length > 0 && (
        <section className="p-6 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-3">
          <div className="flex items-center gap-2">
            <Shield className="w-4 h-4 text-emerald-400" />
            <h2 className="text-sm font-semibold">Server Users</h2>
          </div>
          <div className="space-y-2">
            {users.map((u) => (
              <div
                key={u.id}
                className="p-3 rounded-xl bg-black border border-white/[0.07] flex items-center justify-between text-xs"
              >
                <div>
                  <span className="font-semibold">{u.username}</span>
                  <span className="text-white/45 ml-2">{u.email}</span>
                </div>
                <div className="flex items-center gap-2">
                  <span className="px-2 py-0.5 rounded-md bg-white/[0.07] font-mono text-[10px] uppercase">
                    {u.role}
                  </span>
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
                      <Button
                        variant="danger"
                        size="xs"
                        aria-label={`Delete ${u.username}`}
                        onClick={() => deleteUser.mutate(u.id)}
                      >
                        <TrashBin className="w-3.5 h-3.5" />
                      </Button>
                    </>
                  )}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
