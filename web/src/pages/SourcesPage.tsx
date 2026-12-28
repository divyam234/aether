import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Cloud, Plus, Server, TrashBin } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";
import { appStore } from "@/state/store";
import {
  AmoledDialog,
  AmoledSwitch,
  Button,
  Input,
} from "@/components/ui/primitives";

export function SourcesPage() {
  const queryClient = useQueryClient();
  const accent = useStore(appStore, (s) => s.accent);
  const [installOpen, setInstallOpen] = useState(false);
  const [manifestUrl, setManifestUrl] = useState("");
  const [addonName, setAddonName] = useState("");
  const [priority, setPriority] = useState("10");

  const { data: addons = [], isLoading } = useQuery({
    queryKey: ["addons"],
    queryFn: async () => {
      const { data } = await api.GET("/addons");
      return data?.items ?? [];
    },
  });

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
      setInstallOpen(false);
      setManifestUrl("");
      setAddonName("");
      void queryClient.invalidateQueries({ queryKey: ["addons"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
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
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
            <Server className="w-5 h-5" style={{ color: accent }} /> Sources
            &amp; Add-ons
          </h1>
          <p className="text-xs text-white/45 mt-1">
            Stremio-compatible manifest providers queried alongside local Direct
            Play libraries
          </p>
        </div>
        <Button
          variant="accent"
          accentBg={accent}
          size="sm"
          onClick={() => setInstallOpen(true)}
        >
          <Plus className="w-4 h-4" /> Install Manifest Add-on
        </Button>
      </div>

      {isLoading ? (
        <div className="h-40 rounded-3xl bg-[#09090B] animate-pulse" />
      ) : addons.length === 0 ? (
        <div className="p-12 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center space-y-3">
          <Cloud className="w-8 h-8 mx-auto text-white/30" />
          <p className="text-xs text-white/45">
            No external stream add-ons installed. Local media libraries are
            active automatically.
          </p>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {addons.map((addon) => (
            <div
              key={addon.id}
              className="p-5 rounded-2xl bg-[#09090B] border border-white/[0.09] space-y-4"
            >
              <div className="flex items-start justify-between gap-4">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-semibold truncate">
                      {addon.name}
                    </span>
                    <span className="px-2 py-0.5 rounded-md bg-white/[0.06] font-mono text-[10px] text-white/60">
                      v{addon.version}
                    </span>
                  </div>
                  <div className="font-mono text-[10px] text-white/40 truncate mt-1">
                    {addon.manifestUrl}
                  </div>
                </div>
                <AmoledSwitch
                  checked={addon.enabled}
                  ariaLabel={`Toggle ${addon.name}`}
                  onCheckedChange={(enabled) =>
                    toggleAddon.mutate({ id: addon.id, enabled })
                  }
                />
              </div>
              {addon.description && (
                <p className="text-xs text-white/55 line-clamp-2">
                  {addon.description}
                </p>
              )}
              <div className="flex items-center justify-between pt-2 border-t border-white/[0.06]">
                <span className="font-mono text-[10px] text-white/45">
                  Priority #{addon.priority} · ID: {addon.addonId}
                </span>
                <Button
                  variant="danger"
                  size="xs"
                  onClick={() => deleteAddon.mutate(addon.id)}
                >
                  <TrashBin className="w-3.5 h-3.5" /> Remove
                </Button>
              </div>
            </div>
          ))}
        </div>
      )}

      <AmoledDialog
        open={installOpen}
        onOpenChange={setInstallOpen}
        title="Install Add-on Manifest"
        description="Paste a Stremio-compatible manifest.json URL."
      >
        <div className="space-y-3">
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="addon-url">
              Manifest URL
            </label>
            <Input
              id="addon-url"
              mono
              value={manifestUrl}
              onChange={(e) => setManifestUrl(e.target.value)}
              placeholder="https://example.com/manifest.json"
            />
          </div>
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="addon-name">
              Display Name (optional)
            </label>
            <Input
              id="addon-name"
              value={addonName}
              onChange={(e) => setAddonName(e.target.value)}
              placeholder="Custom Provider"
            />
          </div>
          <div className="space-y-1">
            <label
              className="text-[11px] text-white/60"
              htmlFor="addon-priority"
            >
              Priority (lower = preferred)
            </label>
            <Input
              id="addon-priority"
              type="number"
              value={priority}
              onChange={(e) => setPriority(e.target.value)}
            />
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setInstallOpen(false)}
            >
              Cancel
            </Button>
            <Button
              variant="accent"
              accentBg={accent}
              size="sm"
              disabled={!manifestUrl.trim() || createAddon.isPending}
              onClick={() => createAddon.mutate()}
            >
              Install
            </Button>
          </div>
        </div>
      </AmoledDialog>
    </div>
  );
}
