import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Cloud, Plus, Server, TrashBin } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";
import {
  Badge,
  Button,
  Dialog,
  EmptyState,
  FormField,
  HoldToConfirmButton,
  Input,
  PageHeader,
  Surface,
  Switch,
} from "@/components/ui/primitives";

function InstallAddonDialog({ onClose }: { onClose: () => void }) {
  const queryClient = useQueryClient();
  const [manifestUrl, setManifestUrl] = useState("");
  const [addonName, setAddonName] = useState("");
  const [priority, setPriority] = useState("10");

  const createAddon = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/addons", {
        body: {
          manifestUrl: manifestUrl.trim(),
          name: addonName.trim() || undefined,
          priority: Number(priority) || 10,
          enabled: true,
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: (a) => {
      toast.success(`Installed add-on "${a.name}"`);
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["addons"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="Install Add-on Manifest"
      description="Paste a Stremio-compatible manifest.json URL."
    >
      <div className="space-y-3">
        <FormField label="Manifest URL" htmlFor="addon-url">
          <Input
            id="addon-url"
            mono
            value={manifestUrl}
            onChange={(e) => setManifestUrl(e.target.value)}
            placeholder="https://example.com/manifest.json"
          />
        </FormField>
        <FormField label="Display Name (optional)" htmlFor="addon-name">
          <Input
            id="addon-name"
            value={addonName}
            onChange={(e) => setAddonName(e.target.value)}
            placeholder="Custom Provider"
          />
        </FormField>
        <FormField
          label="Priority (lower = preferred)"
          htmlFor="addon-priority"
        >
          <Input
            id="addon-priority"
            type="number"
            value={priority}
            onChange={(e) => setPriority(e.target.value)}
          />
        </FormField>
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="accent"
            size="sm"
            disabled={!manifestUrl.trim() || createAddon.isPending}
            onClick={() => createAddon.mutate()}
          >
            Install
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

export function SourcesPage() {
  const queryClient = useQueryClient();
  const [installOpen, setInstallOpen] = useState(false);

  const { data: addons = [], isLoading } = useQuery({
    queryKey: ["addons"],
    queryFn: async () => {
      const { data } = await api.GET("/addons");
      return data?.items ?? [];
    },
  });

  const toggleAddon = useMutation({
    mutationFn: async ({ id, enabled }: { id: string; enabled: boolean }) => {
      const { error } = await api.PATCH("/addons/{addonId}", {
        params: { path: { addonId: id } },
        body: { enabled },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () =>
      void queryClient.invalidateQueries({ queryKey: ["addons"] }),
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const deleteAddon = useMutation({
    mutationFn: async (id: string) => {
      const { error } = await api.DELETE("/addons/{addonId}", {
        params: { path: { addonId: id } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Add-on removed");
      void queryClient.invalidateQueries({ queryKey: ["addons"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        icon={Server}
        title="Sources & Add-ons"
        subtitle="Stremio-compatible manifest providers queried alongside local Direct Play libraries"
        actions={
          <Button
            variant="accent"
            size="sm"
            onClick={() => setInstallOpen(true)}
          >
            <Plus className="w-4 h-4" /> Install Manifest Add-on
          </Button>
        }
      />

      {isLoading ? (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {(["src-sk-1", "src-sk-2"] as const).map((key) => (
            <Surface
              key={key}
              variant="card"
              radius="2xl"
              padding="md"
              className="space-y-4"
            >
              <div className="flex items-start justify-between gap-4">
                <div className="space-y-1.5 flex-1">
                  <div className="h-5 w-36 rounded aether-skeleton" />
                  <div className="h-[15px] w-56 rounded aether-skeleton" />
                </div>
                <div className="w-11 h-6 rounded-full aether-skeleton shrink-0" />
              </div>
              <div className="space-y-1.5">
                <div className="h-4 w-full rounded aether-skeleton" />
                <div className="h-4 w-2/3 rounded aether-skeleton" />
              </div>
              <div className="pt-2 border-t border-line-subtle flex items-center justify-between">
                <div className="h-[15px] w-40 rounded aether-skeleton" />
                <div className="h-6 w-28 rounded-xl aether-skeleton" />
              </div>
            </Surface>
          ))}
        </div>
      ) : addons.length === 0 ? (
        <EmptyState
          icon={Cloud}
          message="No external stream add-ons installed. Local media libraries are active automatically."
        />
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {addons.map((addon) => (
            <Surface
              key={addon.id}
              variant="card"
              radius="2xl"
              padding="md"
              className="space-y-4"
            >
              <div className="flex items-start justify-between gap-4">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-semibold truncate">
                      {addon.name}
                    </span>
                    <Badge tone="neutral" shape="tag" mono>
                      v{addon.version}
                    </Badge>
                  </div>
                  <div className="font-mono text-[10px] text-ink-faint truncate mt-1">
                    {addon.manifestUrl}
                  </div>
                </div>
                <Switch
                  checked={addon.enabled}
                  ariaLabel={`Toggle ${addon.name}`}
                  onCheckedChange={(enabled) =>
                    toggleAddon.mutate({ id: addon.id, enabled })
                  }
                />
              </div>
              {addon.description && (
                <p className="text-xs text-ink-muted line-clamp-2">
                  {addon.description}
                </p>
              )}
              <div className="flex items-center justify-between pt-2 border-t border-line-subtle">
                <span className="font-mono tabular-nums text-[10px] text-ink-subtle">
                  Priority #{addon.priority} · ID: {addon.addonId}
                </span>
                <HoldToConfirmButton
                  disabled={deleteAddon.isPending}
                  onConfirm={() => deleteAddon.mutate(addon.id)}
                  hint="Hold to remove add-on"
                >
                  <TrashBin className="w-3.5 h-3.5" /> Hold to Remove
                </HoldToConfirmButton>
              </div>
            </Surface>
          ))}
        </div>
      )}

      {installOpen && (
        <InstallAddonDialog onClose={() => setInstallOpen(false)} />
      )}
    </div>
  );
}
