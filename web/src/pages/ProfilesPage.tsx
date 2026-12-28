import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import {
  Check,
  Display,
  Lock,
  Persons,
  Plus,
  TrashBin,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage, type Profile } from "@/api/client";
import { ACCENT_PRESETS, appStore, setSession } from "@/state/store";
import {
  AmoledDialog,
  AmoledSwitch,
  Button,
  Input,
} from "@/components/ui/primitives";

export function ProfilesPage() {
  const queryClient = useQueryClient();
  const accent = useStore(appStore, (s) => s.accent);
  const activeProfile = useStore(appStore, (s) => s.activeProfile);

  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [color, setColor] = useState<string>(ACCENT_PRESETS[0].hex);
  const [pin, setPin] = useState("");
  const [isKids, setIsKids] = useState(false);

  const [pinTarget, setPinTarget] = useState<Profile | null>(null);
  const [pinInput, setPinInput] = useState("");

  const [tvCode, setTvCode] = useState("");

  const { data: profiles = [], isLoading } = useQuery({
    queryKey: ["profiles"],
    queryFn: async () => {
      const { data } = await api.GET("/profiles");
      return data?.items ?? [];
    },
  });

  const selectProfile = useMutation({
    mutationFn: async ({
      profileId,
      pinCode,
    }: {
      profileId: string;
      pinCode?: string;
    }) => {
      const { data, error } = await api.POST("/profiles/{profileId}/select", {
        params: { path: { profileId } },
        body: pinCode ? { pin: pinCode } : {},
      });
      if (error || !data)
        throw new Error(extractErrorMessage(error, "Could not switch profile"));
      return data;
    },
    onSuccess: (auth) => {
      setSession(auth);
      setPinTarget(null);
      setPinInput("");
      toast.success(`Switched to ${auth.activeProfile?.name ?? "profile"}`);
      void queryClient.invalidateQueries();
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const createProfile = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/profiles", {
        body: {
          name: name.trim(),
          accentColor: color,
          pin: pin.trim() || undefined,
          isKids,
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: (created) => {
      toast.success(`Profile "${created.name}" created`);
      setCreateOpen(false);
      setName("");
      setPin("");
      setIsKids(false);
      void queryClient.invalidateQueries({ queryKey: ["profiles"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const deleteProfile = useMutation({
    mutationFn: async (profileId: string) => {
      const { error } = await api.DELETE("/profiles/{profileId}", {
        params: { path: { profileId } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Profile deleted");
      void queryClient.invalidateQueries({ queryKey: ["profiles"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const authorizeTv = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST("/auth/device/authorize", {
        body: {
          userCode: tvCode.trim().toUpperCase(),
          profileId: activeProfile?.id,
        },
      });
      if (error)
        throw new Error(
          extractErrorMessage(error, "Invalid or expired TV code"),
        );
    },
    onSuccess: () => {
      toast.success("TV device authorized");
      setTvCode("");
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const handleSelectClick = (profile: Profile) => {
    if (profile.hasPin) {
      setPinTarget(profile);
      setPinInput("");
      return;
    }
    selectProfile.mutate({ profileId: profile.id });
  };

  return (
    <div className="p-6 sm:p-10 space-y-10">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
            <Persons className="w-5 h-5" style={{ color: accent }} /> Profiles
          </h1>
          <p className="text-xs text-white/45 mt-1">
            Separate watch progress, collections, PIN locks, and AMOLED accent
            preferences
          </p>
        </div>
        <Button
          variant="accent"
          accentBg={accent}
          size="sm"
          data-testid="new-profile-btn"
          onClick={() => setCreateOpen(true)}
        >
          <Plus className="w-4 h-4" /> New Profile
        </Button>
      </div>

      {isLoading ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4 animate-pulse">
          {Array.from({ length: 3 }).map((_, i) => (
            <div key={i} className="h-36 rounded-3xl bg-[#09090B]" />
          ))}
        </div>
      ) : (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          {profiles.map((p) => {
            const isCurrent = activeProfile?.id === p.id;
            const initials = p.name.slice(0, 2).toUpperCase();
            return (
              <div
                key={p.id}
                className={`p-5 rounded-3xl bg-[#09090B] border transition-all space-y-4 ${
                  isCurrent
                    ? "border-white/35"
                    : "border-white/[0.08] hover:border-white/[0.2]"
                }`}
              >
                <div className="flex items-center justify-between gap-3">
                  <div className="flex items-center gap-3 min-w-0">
                    <div
                      style={{
                        borderColor: p.accentColor,
                        color: p.accentColor,
                      }}
                      className="w-11 h-11 rounded-full bg-black border-2 font-bold text-sm flex items-center justify-center shrink-0"
                    >
                      {initials}
                    </div>
                    <div className="min-w-0">
                      <div className="text-sm font-semibold truncate flex items-center gap-1.5">
                        {p.name}
                        {p.hasPin && <Lock className="w-3 h-3 text-white/45" />}
                      </div>
                      <div className="font-mono text-[10px] text-white/45">
                        {p.isKids ? "Kids Profile" : "Standard"} ·{" "}
                        {p.accentColor}
                      </div>
                    </div>
                  </div>
                  {isCurrent && (
                    <span className="px-2.5 py-0.5 rounded-full bg-emerald-500/15 text-emerald-400 font-mono text-[10px] flex items-center gap-1">
                      <Check className="w-3 h-3" /> Active
                    </span>
                  )}
                </div>

                <div className="flex items-center justify-between gap-2 pt-2 border-t border-white/[0.06]">
                  <Button
                    variant={isCurrent ? "surface" : "accent"}
                    accentBg={accent}
                    size="xs"
                    disabled={isCurrent || selectProfile.isPending}
                    onClick={() => handleSelectClick(p)}
                  >
                    {isCurrent ? "Current Profile" : "Switch to Profile"}
                  </Button>
                  {profiles.length > 1 && !isCurrent && (
                    <Button
                      variant="danger"
                      size="xs"
                      onClick={() => deleteProfile.mutate(p.id)}
                    >
                      <TrashBin className="w-3.5 h-3.5" />
                    </Button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}

      {/* TV DEVICE CODE AUTHORIZATION */}
      <section className="max-w-lg p-6 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-4">
        <div className="flex items-center gap-2.5">
          <Display className="w-4 h-4" style={{ color: accent }} />
          <h2 className="text-sm font-semibold">
            Authorize TV / Living Room Client
          </h2>
        </div>
        <p className="text-xs text-white/50">
          Enter the 4-character pairing code displayed on your TV screen to sign
          it in under your active profile.
        </p>
        <div className="flex gap-2">
          <Input
            mono
            value={tvCode}
            onChange={(e) => setTvCode(e.target.value.toUpperCase())}
            placeholder="ABCD"
            maxLength={8}
            className="uppercase tracking-[0.25em]"
          />
          <Button
            variant="accent"
            accentBg={accent}
            size="sm"
            disabled={!tvCode.trim() || authorizeTv.isPending}
            onClick={() => authorizeTv.mutate()}
          >
            Authorize
          </Button>
        </div>
      </section>

      {/* CREATE PROFILE DIALOG */}
      <AmoledDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title="New Profile"
        description="Create a dedicated household or kids profile."
      >
        <div className="space-y-4">
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="prof-name">
              Profile Name
            </label>
            <Input
              id="prof-name"
              data-testid="profile-name-input"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Cinema Room"
            />
          </div>
          <div className="space-y-1.5">
            <div className="text-[11px] text-white/60">Accent Color</div>
            <div className="flex items-center gap-2">
              {ACCENT_PRESETS.map((preset) => (
                <button
                  key={preset.hex}
                  type="button"
                  title={preset.name}
                  onClick={() => setColor(preset.hex)}
                  style={{ backgroundColor: preset.hex }}
                  className={`w-7 h-7 rounded-full cursor-pointer transition-transform ${
                    color === preset.hex
                      ? "ring-2 ring-white ring-offset-2 ring-offset-black scale-110"
                      : ""
                  }`}
                />
              ))}
            </div>
          </div>
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="prof-pin">
              Optional 4-Digit PIN
            </label>
            <Input
              id="prof-pin"
              mono
              type="password"
              value={pin}
              onChange={(e) => setPin(e.target.value)}
              placeholder="Leave blank for no PIN"
            />
          </div>
          <div className="flex items-center justify-between">
            <span className="text-xs text-white/75">Kids Mode</span>
            <AmoledSwitch
              checked={isKids}
              onCheckedChange={setIsKids}
              ariaLabel="Kids Mode"
            />
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setCreateOpen(false)}
            >
              Cancel
            </Button>
            <Button
              variant="accent"
              accentBg={accent}
              size="sm"
              data-testid="profile-save-btn"
              disabled={!name.trim() || createProfile.isPending}
              onClick={() => createProfile.mutate()}
            >
              Create Profile
            </Button>
          </div>
        </div>
      </AmoledDialog>

      {/* PIN ENTRY DIALOG */}
      <AmoledDialog
        open={!!pinTarget}
        onOpenChange={(open) => {
          if (!open) setPinTarget(null);
        }}
        title={`Unlock ${pinTarget?.name ?? "Profile"}`}
        description="Enter this profile's PIN to switch."
      >
        <div className="space-y-4">
          <Input
            mono
            type="password"
            value={pinInput}
            onChange={(e) => setPinInput(e.target.value)}
            placeholder="PIN"
          />
          <div className="flex justify-end gap-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setPinTarget(null)}
            >
              Cancel
            </Button>
            <Button
              variant="accent"
              accentBg={accent}
              size="sm"
              disabled={!pinInput.trim() || selectProfile.isPending}
              onClick={() => {
                if (pinTarget) {
                  selectProfile.mutate({
                    profileId: pinTarget.id,
                    pinCode: pinInput.trim(),
                  });
                }
              }}
            >
              Unlock
            </Button>
          </div>
        </div>
      </AmoledDialog>
    </div>
  );
}
