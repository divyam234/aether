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
import { cn } from "@/lib/cn";
import { ACCENT_PRESETS, appStore, setSession } from "@/state/store";
import { toSafeCssColor } from "@/styles/color";
import {
  Badge,
  BaseButton,
  Button,
  Dialog,
  FormField,
  HoldToConfirmButton,
  Input,
  PageHeader,
  ProfileAvatar,
  Surface,
  Switch,
  Tooltip,
  TooltipProvider,
} from "@/components/ui/primitives";

function CreateProfileDialog({ onClose }: { onClose: () => void }) {
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const [color, setColor] = useState(ACCENT_PRESETS[0].value);
  const [pin, setPin] = useState("");
  const [isKids, setIsKids] = useState(false);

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
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["profiles"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="New Profile"
      description="Create a dedicated household or kids profile."
    >
      <div className="space-y-4">
        <FormField label="Profile Name" htmlFor="prof-name">
          <Input
            id="prof-name"
            data-testid="profile-name-input"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Cinema Room"
          />
        </FormField>
        <div className="space-y-1.5">
          <div className="text-[11px] font-medium text-ink-muted">
            Accent Color
          </div>
          <div className="flex items-center gap-2">
            {ACCENT_PRESETS.map((preset) => (
              <Tooltip key={preset.id} content={preset.name}>
                <BaseButton
                  type="button"
                  aria-label={preset.name}
                  onClick={() => setColor(preset.value)}
                  style={{ backgroundColor: preset.value }}
                  className={cn(
                    "w-7 h-7 rounded-full cursor-pointer transition-[transform,box-shadow] duration-150 ease-[var(--ease-silky)] aether-press focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
                    color === preset.value &&
                      "ring-2 ring-focus ring-offset-2 ring-offset-canvas scale-110",
                  )}
                />
              </Tooltip>
            ))}
          </div>
        </div>
        <FormField label="Optional 4-Digit PIN" htmlFor="prof-pin">
          <Input
            id="prof-pin"
            mono
            type="password"
            value={pin}
            onChange={(e) => setPin(e.target.value)}
            placeholder="Leave blank for no PIN"
          />
        </FormField>
        <div className="flex items-center justify-between">
          <span className="text-xs text-ink-secondary">Kids Mode</span>
          <Switch
            checked={isKids}
            onCheckedChange={setIsKids}
            ariaLabel="Kids Mode"
          />
        </div>
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="accent"
            size="sm"
            data-testid="profile-save-btn"
            disabled={!name.trim() || createProfile.isPending}
            onClick={() => createProfile.mutate()}
          >
            Create Profile
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

function UnlockProfileDialog({
  profile,
  isPending,
  onUnlock,
  onClose,
}: {
  profile: Profile;
  isPending: boolean;
  onUnlock: (pinCode: string) => void;
  onClose: () => void;
}) {
  const [pinInput, setPinInput] = useState("");

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={`Unlock ${profile.name}`}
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
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="accent"
            size="sm"
            disabled={!pinInput.trim() || isPending}
            onClick={() => onUnlock(pinInput.trim())}
          >
            Unlock
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

export function ProfilesPage() {
  const queryClient = useQueryClient();
  const activeProfile = useStore(appStore, (s) => s.activeProfile);

  const [createOpen, setCreateOpen] = useState(false);
  const [pinTarget, setPinTarget] = useState<Profile | null>(null);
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
      toast.success(`Switched to ${auth.activeProfile?.name ?? "profile"}`);
      void queryClient.invalidateQueries();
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
      return;
    }
    selectProfile.mutate({ profileId: profile.id });
  };

  return (
    <TooltipProvider>
      <div className="p-6 sm:p-10 space-y-10">
        <PageHeader
          icon={Persons}
          title="Profiles"
          subtitle="Separate watch progress, collections, PIN locks, and accent preferences"
          actions={
            <Button
              variant="accent"
              size="sm"
              data-testid="new-profile-btn"
              onClick={() => setCreateOpen(true)}
            >
              <Plus className="w-4 h-4" /> New Profile
            </Button>
          }
        />

        {isLoading ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
            {(["pf-1", "pf-2"] as const).map((key) => (
              <Surface
                key={key}
                variant="card"
                radius="3xl"
                padding="md"
                className="space-y-4"
              >
                <div className="flex items-center gap-3">
                  <div className="w-11 h-11 rounded-full aether-skeleton shrink-0" />
                  <div className="space-y-1.5 flex-1">
                    <div className="h-5 w-24 rounded aether-skeleton" />
                    <div className="h-[15px] w-36 rounded aether-skeleton" />
                  </div>
                </div>
                <div className="pt-2 border-t border-line-subtle min-h-[35px] flex items-center">
                  <div className="h-[26px] w-28 rounded-xl aether-skeleton" />
                </div>
              </Surface>
            ))}
          </div>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
            {profiles.map((p) => {
              const isCurrent = activeProfile?.id === p.id;
              const initials = p.name.slice(0, 2).toUpperCase();
              const ringColor = toSafeCssColor(
                p.accentColor,
                "var(--color-accent)",
              );
              return (
                <Surface
                  key={p.id}
                  variant="card"
                  radius="3xl"
                  padding="md"
                  className={cn(
                    "space-y-4",
                    isCurrent
                      ? "border-line-hover"
                      : "hover:border-line-strong",
                  )}
                >
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex items-center gap-3 min-w-0">
                      <ProfileAvatar
                        src={p.avatarUrl}
                        alt={p.name}
                        initials={initials}
                        color={ringColor}
                        size="lg"
                      />
                      <div className="min-w-0">
                        <div className="text-sm font-semibold truncate flex items-center gap-1.5">
                          {p.name}
                          {p.hasPin && (
                            <Lock className="w-3 h-3 text-ink-subtle" />
                          )}
                        </div>
                        <div className="font-mono text-[10px] text-ink-subtle">
                          {p.isKids ? "Kids Profile" : "Standard"} ·{" "}
                          {p.accentColor}
                        </div>
                      </div>
                    </div>
                    {isCurrent && (
                      <Badge tone="success" shape="pill" mono>
                        <Check className="w-3 h-3" /> Active
                      </Badge>
                    )}
                  </div>

                  <div className="flex items-center justify-between gap-2 pt-2 border-t border-line-subtle min-h-[35px]">
                    <Button
                      variant={isCurrent ? "surface" : "accent"}
                      size="xs"
                      disabled={isCurrent || selectProfile.isPending}
                      onClick={() => handleSelectClick(p)}
                    >
                      {isCurrent ? "Current Profile" : "Switch to Profile"}
                    </Button>
                    {profiles.length > 1 && !isCurrent && (
                      <HoldToConfirmButton
                        ariaLabel={`Delete ${p.name}`}
                        disabled={deleteProfile.isPending}
                        onConfirm={() => deleteProfile.mutate(p.id)}
                        hint="Hold to delete profile"
                      >
                        <TrashBin className="w-3.5 h-3.5" />
                      </HoldToConfirmButton>
                    )}
                  </div>
                </Surface>
              );
            })}
          </div>
        )}

        {/* TV DEVICE CODE AUTHORIZATION */}
        <Surface
          variant="card"
          radius="3xl"
          padding="lg"
          className="max-w-lg space-y-4"
        >
          <div className="flex items-center gap-2.5">
            <Display className="w-4 h-4 text-accent" />
            <h2 className="text-sm font-semibold">
              Authorize TV / Living Room Client
            </h2>
          </div>
          <p className="text-xs text-ink-muted">
            Enter the 4-character pairing code displayed on your TV screen to
            sign it in under your active profile.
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
              size="sm"
              disabled={!tvCode.trim() || authorizeTv.isPending}
              onClick={() => authorizeTv.mutate()}
            >
              Authorize
            </Button>
          </div>
        </Surface>

        {createOpen && (
          <CreateProfileDialog onClose={() => setCreateOpen(false)} />
        )}

        {pinTarget && (
          <UnlockProfileDialog
            profile={pinTarget}
            isPending={selectProfile.isPending}
            onClose={() => setPinTarget(null)}
            onUnlock={(pinCode) =>
              selectProfile.mutate({ profileId: pinTarget.id, pinCode })
            }
          />
        )}
      </div>
    </TooltipProvider>
  );
}
