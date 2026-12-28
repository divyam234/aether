import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import {
  ArrowUpRightFromSquare,
  Cloud,
  Key,
  Plus,
  Server,
  Thunderbolt,
  TrashBin,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage, type DebridProvider } from "@/api/client";
import { appStore } from "@/state/store";
import {
  Badge,
  Button,
  Dialog,
  EmptyState,
  FormField,
  HoldToConfirmButton,
  Input,
  PageHeader,
  Select,
  Surface,
  SwapLabel,
  Switch,
} from "@/components/ui/primitives";

type ActiveSourcesDialog = "addon" | "debrid" | null;

const DEBRID_PROVIDER_OPTIONS = [
  { value: "realdebrid", label: "Real-Debrid" },
  { value: "torbox", label: "TorBox" },
  { value: "alldebrid", label: "AllDebrid" },
  { value: "premiumize", label: "Premiumize" },
  { value: "debridlink", label: "Debrid-Link" },
  { value: "offcloud", label: "Offcloud" },
  { value: "easydebrid", label: "EasyDebrid" },
] as const;

function providerDisplayName(provider: DebridProvider): string {
  return (
    DEBRID_PROVIDER_OPTIONS.find((opt) => opt.value === provider)?.label ??
    provider
  );
}

function resourceBadgeTone(resource: string) {
  switch (resource) {
    case "stream":
      return "info" as const;
    case "catalog":
      return "success" as const;
    case "subtitles":
      return "warning" as const;
    default:
      return "neutral" as const;
  }
}

function debridStatusTone(status?: string) {
  switch (status?.toLowerCase()) {
    case "active":
    case "premium":
      return "success" as const;
    case "error":
    case "expired":
      return "danger" as const;
    default:
      return "info" as const;
  }
}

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
      void queryClient.invalidateQueries({ queryKey: ["catalog-browse"] });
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
      description="Paste a Stremio-compatible manifest URL (https://.../manifest.json or stremio://...)."
    >
      <div className="space-y-3">
        <FormField label="Manifest URL" htmlFor="addon-url">
          <Input
            id="addon-url"
            data-testid="addon-url-input"
            mono
            value={manifestUrl}
            onChange={(e) => setManifestUrl(e.target.value)}
            placeholder="https://example.com/manifest.json or stremio://..."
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
            data-testid="addon-install-submit"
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

function AddDebridDialog({ onClose }: { onClose: () => void }) {
  const queryClient = useQueryClient();
  const [provider, setProvider] = useState<DebridProvider>("realdebrid");
  const [label, setLabel] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [priority, setPriority] = useState("10");

  const createDebrid = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/debrid", {
        body: {
          provider,
          label: label.trim() || undefined,
          apiKey: apiKey.trim(),
          priority: Number(priority) || 10,
          enabled: true,
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: (acct) => {
      toast.success(`Added "${acct.label}"`);
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["debrid-accounts"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="Add Debrid Account"
      description="Keys are encrypted at rest with AES-256-GCM and never returned in API responses."
    >
      <div className="space-y-3">
        <FormField label="Provider" htmlFor="debrid-provider">
          <Select
            id="debrid-provider"
            value={provider}
            onValueChange={setProvider}
            options={DEBRID_PROVIDER_OPTIONS}
            fullWidth
          />
        </FormField>
        <FormField label="API Key" htmlFor="debrid-apikey">
          <Input
            id="debrid-apikey"
            data-testid="debrid-apikey-input"
            type="password"
            mono
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder="Paste provider API key"
          />
        </FormField>
        <FormField label="Label (optional)" htmlFor="debrid-label">
          <Input
            id="debrid-label"
            data-testid="debrid-label-input"
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder={providerDisplayName(provider)}
          />
        </FormField>
        <FormField
          label="Priority (lower = preferred)"
          htmlFor="debrid-priority"
        >
          <Input
            id="debrid-priority"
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
            data-testid="debrid-save-btn"
            disabled={!apiKey.trim() || createDebrid.isPending}
            onClick={() => createDebrid.mutate()}
          >
            Save Account
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

export function SourcesPage() {
  const queryClient = useQueryClient();
  const user = useStore(appStore, (s) => s.user);
  const isAdmin = user?.role === "admin";
  const [activeDialog, setActiveDialog] = useState<ActiveSourcesDialog>(null);
  const [testingId, setTestingId] = useState<string | null>(null);

  const { data: addons = [], isLoading } = useQuery({
    queryKey: ["addons"],
    queryFn: async () => {
      const { data } = await api.GET("/addons");
      return data?.items ?? [];
    },
  });

  const { data: debridAccounts = [], isLoading: debridLoading } = useQuery({
    queryKey: ["debrid-accounts"],
    queryFn: async () => {
      const { data } = await api.GET("/debrid");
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
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["addons"] });
      void queryClient.invalidateQueries({ queryKey: ["catalog-browse"] });
    },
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
      void queryClient.invalidateQueries({ queryKey: ["catalog-browse"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const toggleDebrid = useMutation({
    mutationFn: async ({ id, enabled }: { id: string; enabled: boolean }) => {
      const { error } = await api.PATCH("/debrid/{accountId}", {
        params: { path: { accountId: id } },
        body: { enabled },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () =>
      void queryClient.invalidateQueries({ queryKey: ["debrid-accounts"] }),
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const deleteDebrid = useMutation({
    mutationFn: async (id: string) => {
      const { error } = await api.DELETE("/debrid/{accountId}", {
        params: { path: { accountId: id } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Debrid account removed");
      void queryClient.invalidateQueries({ queryKey: ["debrid-accounts"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const testDebrid = useMutation({
    mutationFn: async (id: string) => {
      setTestingId(id);
      const { data, error } = await api.POST("/debrid/{accountId}/test", {
        params: { path: { accountId: id } },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: (res) => {
      if (res.ok) {
        toast.success(
          res.username
            ? `Connected as ${res.username} (${res.status})`
            : `Connection ok (${res.status})`,
        );
      } else {
        toast.error(res.message || "Connection test failed");
      }
      void queryClient.invalidateQueries({ queryKey: ["debrid-accounts"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
    onSettled: () => setTestingId(null),
  });

  return (
    <div className="p-6 sm:p-10 space-y-8">
      <PageHeader
        icon={Server}
        title="Sources & Add-ons"
        subtitle="Stremio manifests and multi-debrid accounts resolved alongside local libraries"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {isAdmin && (
              <Button
                variant="surface"
                size="sm"
                data-testid="add-debrid-btn"
                onClick={() => setActiveDialog("debrid")}
              >
                <Key className="w-4 h-4" /> Add Debrid
              </Button>
            )}
            <Button
              variant="accent"
              size="sm"
              data-testid="install-addon-btn"
              onClick={() => setActiveDialog("addon")}
            >
              <Plus className="w-4 h-4" /> Install Add-on
            </Button>
          </div>
        }
      />

      {/* Stremio Add-ons */}
      <section className="space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold">Stremio Add-ons</h2>
          <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
            {addons.length} installed
          </span>
        </div>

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
                {(addon.resources.length > 0 || addon.catalogs.length > 0) && (
                  <div className="flex flex-wrap items-center gap-1.5">
                    {addon.resources.map((res) => (
                      <Badge
                        key={res}
                        tone={resourceBadgeTone(res)}
                        shape="tag"
                        mono
                      >
                        {res}
                      </Badge>
                    ))}
                    {addon.catalogs.length > 0 && (
                      <Badge tone="neutral" shape="tag" mono>
                        {addon.catalogs.length}{" "}
                        {addon.catalogs.length === 1 ? "catalog" : "catalogs"}
                      </Badge>
                    )}
                  </div>
                )}
                <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-line-subtle">
                  <span className="font-mono tabular-nums text-[10px] text-ink-subtle">
                    Priority #{addon.priority} · ID: {addon.addonId}
                  </span>
                  <div className="flex items-center gap-2">
                    {addon.configurable && addon.configureUrl && (
                      <Button
                        variant="ghost"
                        size="xs"
                        onClick={() =>
                          window.open(
                            addon.configureUrl,
                            "_blank",
                            "noopener,noreferrer",
                          )
                        }
                      >
                        <ArrowUpRightFromSquare className="w-3.5 h-3.5" />{" "}
                        Configure
                      </Button>
                    )}
                    <HoldToConfirmButton
                      disabled={deleteAddon.isPending}
                      onConfirm={() => deleteAddon.mutate(addon.id)}
                      hint="Hold to remove add-on"
                    >
                      <TrashBin className="w-3.5 h-3.5" /> Hold to Remove
                    </HoldToConfirmButton>
                  </div>
                </div>
              </Surface>
            ))}
          </div>
        )}
      </section>

      {/* Multi-Debrid Services */}
      <section className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-semibold">Multi-Debrid Services</h2>
          <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
            {debridAccounts.length} configured · Encrypted at rest · Priority
            failover
          </span>
        </div>

        {debridLoading ? (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {(["deb-sk-1", "deb-sk-2"] as const).map((key) => (
              <Surface
                key={key}
                variant="card"
                radius="2xl"
                padding="md"
                className="space-y-4"
              >
                <div className="flex items-start justify-between gap-4">
                  <div className="flex items-center gap-3 flex-1">
                    <div className="w-9 h-9 rounded-xl aether-skeleton shrink-0" />
                    <div className="space-y-1.5 flex-1">
                      <div className="h-5 w-40 rounded aether-skeleton" />
                      <div className="h-[15px] w-48 rounded aether-skeleton" />
                    </div>
                  </div>
                  <div className="w-11 h-6 rounded-full aether-skeleton shrink-0" />
                </div>
                <div className="pt-2 border-t border-line-subtle flex items-center justify-between">
                  <div className="h-[15px] w-24 rounded aether-skeleton" />
                  <div className="h-6 w-36 rounded-xl aether-skeleton" />
                </div>
              </Surface>
            ))}
          </div>
        ) : debridAccounts.length === 0 ? (
          <EmptyState
            icon={Thunderbolt}
            message="No debrid accounts configured. Add Real-Debrid, TorBox, AllDebrid, Premiumize, Debrid-Link, Offcloud, or EasyDebrid to stream torrent add-ons over HTTPS."
          />
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {debridAccounts.map((acct) => (
              <Surface
                key={acct.id}
                variant="card"
                radius="2xl"
                padding="md"
                className="space-y-4"
              >
                <div className="flex items-start justify-between gap-4">
                  <div className="flex items-center gap-3 min-w-0">
                    <div className="w-9 h-9 rounded-xl bg-warning-soft text-warning flex items-center justify-center shrink-0">
                      <Thunderbolt className="w-4 h-4" />
                    </div>
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-semibold truncate">
                          {acct.label}
                        </span>
                        <Badge tone="neutral" shape="tag">
                          {providerDisplayName(acct.provider)}
                        </Badge>
                        {acct.accountStatus && (
                          <Badge
                            tone={debridStatusTone(acct.accountStatus)}
                            shape="tag"
                            mono
                          >
                            {acct.accountStatus}
                          </Badge>
                        )}
                      </div>
                      <div className="font-mono tabular-nums text-[10px] text-ink-faint truncate mt-1">
                        Key: {acct.keyPreview}
                        {acct.accountUsername
                          ? ` · @${acct.accountUsername}`
                          : ""}
                        {acct.expiresAt
                          ? ` · Expires ${new Date(acct.expiresAt).toLocaleDateString()}`
                          : ""}
                      </div>
                    </div>
                  </div>
                  {isAdmin ? (
                    <Switch
                      checked={acct.enabled}
                      ariaLabel={`Toggle ${acct.label}`}
                      onCheckedChange={(enabled) =>
                        toggleDebrid.mutate({ id: acct.id, enabled })
                      }
                    />
                  ) : (
                    <Badge
                      tone={acct.enabled ? "success" : "neutral"}
                      shape="pill"
                      mono
                    >
                      {acct.enabled ? "Enabled" : "Paused"}
                    </Badge>
                  )}
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-line-subtle">
                  <span className="font-mono tabular-nums text-[10px] text-ink-subtle">
                    Priority #{acct.priority}
                  </span>
                  {isAdmin && (
                    <div className="flex items-center gap-2">
                      <Button
                        variant="surface"
                        size="xs"
                        disabled={testingId === acct.id}
                        onClick={() => testDebrid.mutate(acct.id)}
                      >
                        <SwapLabel
                          active={testingId === acct.id ? "Testing…" : "Test"}
                          options={["Test", "Testing…"]}
                        />
                      </Button>
                      <HoldToConfirmButton
                        disabled={deleteDebrid.isPending}
                        onConfirm={() => deleteDebrid.mutate(acct.id)}
                        hint="Hold to remove debrid account"
                      >
                        <TrashBin className="w-3.5 h-3.5" /> Hold to Remove
                      </HoldToConfirmButton>
                    </div>
                  )}
                </div>
              </Surface>
            ))}
          </div>
        )}
      </section>

      {activeDialog === "addon" && (
        <InstallAddonDialog onClose={() => setActiveDialog(null)} />
      )}
      {activeDialog === "debrid" && (
        <AddDebridDialog onClose={() => setActiveDialog(null)} />
      )}
    </div>
  );
}
