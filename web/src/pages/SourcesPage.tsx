import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import {
  ArrowsRotateRight,
  ArrowUpRightFromSquare,
  Cloud,
  Cpu,
  Database,
  Globe,
  Key,
  ListUl,
  Plus,
  Server,
  Thunderbolt,
  TrashBin,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import {
  api,
  extractErrorMessage,
  type CuratedListKind,
  type CuratedListProvider,
  type DebridProvider,
  type DiscoveryProviderKind,
  type EmbeddingStatus,
} from "@/api/client";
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
  ProgressBar,
  Select,
  Surface,
  SwapLabel,
  Switch,
} from "@/components/ui/primitives";

type ActiveSourcesDialog =
  | { kind: "addon" }
  | { kind: "debrid" }
  | { kind: "discovery-key"; provider: DiscoveryProviderKind }
  | { kind: "curated-list" }
  | { kind: "embeddings" }
  | null;

const EMBEDDING_MODEL_PRESETS = [
  { value: "embeddinggemma-300m", label: "EmbeddingGemma-300M (Recommended)" },
  { value: "qwen3-embedding-0.6b", label: "Qwen3-Embedding-0.6B" },
  { value: "qwen3-embedding-4b", label: "Qwen3-Embedding-4B" },
  { value: "nomic-embed-text", label: "Nomic Embed Text" },
  { value: "custom", label: "Custom Model ID" },
] as const;

const DEBRID_PROVIDER_OPTIONS = [
  { value: "realdebrid", label: "Real-Debrid" },
  { value: "torbox", label: "TorBox" },
  { value: "alldebrid", label: "AllDebrid" },
  { value: "premiumize", label: "Premiumize" },
  { value: "debridlink", label: "Debrid-Link" },
  { value: "offcloud", label: "Offcloud" },
  { value: "easydebrid", label: "EasyDebrid" },
] as const;

const CURATED_PROVIDER_OPTIONS = [
  { value: "trakt", label: "Trakt" },
  { value: "mdblist", label: "MDBList" },
] as const;

const CURATED_KIND_OPTIONS = [
  { value: "mixed", label: "Mixed" },
  { value: "movie", label: "Movies" },
  { value: "series", label: "Series" },
] as const;

const DISCOVERY_PROVIDER_META: Record<
  DiscoveryProviderKind,
  { name: string; description: string; placeholder: string }
> = {
  anilist: {
    name: "AniList",
    description: "Seasonal anime & airing schedule (no key required)",
    placeholder: "",
  },
  mdblist: {
    name: "MDBList",
    description: "Community & personal curated lists",
    placeholder: "Paste MDBList API key",
  },
  trakt: {
    name: "Trakt",
    description: "Trending, anticipated & user lists",
    placeholder: "Paste Trakt Client ID",
  },
};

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

function ConfigureDiscoveryKeyDialog({
  provider,
  onClose,
}: {
  provider: DiscoveryProviderKind;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const [apiKey, setApiKey] = useState("");
  const meta = DISCOVERY_PROVIDER_META[provider];

  const saveKey = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.PUT("/discovery/providers/{provider}", {
        params: { path: { provider } },
        body: { apiKey: apiKey.trim(), enabled: true },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: () => {
      toast.success(`Saved ${meta.name} credentials`);
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["discovery-providers"] });
      void queryClient.invalidateQueries({ queryKey: ["discover-explore"] });
      void queryClient.invalidateQueries({ queryKey: ["release-calendar"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={`Configure ${meta.name}`}
      description="Keys are encrypted at rest with AES-256-GCM and never returned in API responses."
    >
      <div className="space-y-3">
        <FormField label="API Key / Client ID" htmlFor="discovery-key">
          <Input
            id="discovery-key"
            data-testid="discovery-key-input"
            type="password"
            mono
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder={meta.placeholder}
          />
        </FormField>
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="accent"
            size="sm"
            data-testid="discovery-key-save-btn"
            disabled={!apiKey.trim() || saveKey.isPending}
            onClick={() => saveKey.mutate()}
          >
            Save Key
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

function AddCuratedListDialog({ onClose }: { onClose: () => void }) {
  const queryClient = useQueryClient();
  const [provider, setProvider] = useState<CuratedListProvider>("trakt");
  const [name, setName] = useState("");
  const [externalRef, setExternalRef] = useState("");
  const [kind, setKind] = useState<CuratedListKind>("mixed");
  const [priority, setPriority] = useState("100");

  const createList = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/discovery/lists", {
        body: {
          provider,
          name: name.trim(),
          externalRef: externalRef.trim(),
          kind,
          priority: Number(priority) || 100,
          enabled: true,
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: (list) => {
      toast.success(`Added curated list "${list.name}"`);
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["curated-lists"] });
      void queryClient.invalidateQueries({ queryKey: ["discover-explore"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="Add Curated List"
      description="Connect a Trakt preset/list or MDBList URL/ID to surface as a Discover shelf."
    >
      <div className="space-y-3">
        <FormField label="Provider" htmlFor="curated-provider">
          <Select
            id="curated-provider"
            value={provider}
            onValueChange={setProvider}
            options={CURATED_PROVIDER_OPTIONS}
            fullWidth
          />
        </FormField>
        <FormField label="Shelf Name" htmlFor="curated-name">
          <Input
            id="curated-name"
            data-testid="curated-list-name-input"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Trending Movies"
          />
        </FormField>
        <FormField
          label={
            provider === "trakt"
              ? "Reference (e.g. trending/movies or users/alice/lists/scifi)"
              : "Reference (numeric ID, user/slug, or full mdblist.com URL)"
          }
          htmlFor="curated-ref"
        >
          <Input
            id="curated-ref"
            data-testid="curated-list-ref-input"
            mono
            value={externalRef}
            onChange={(e) => setExternalRef(e.target.value)}
            placeholder={
              provider === "trakt" ? "trending/movies" : "alice/top-sci-fi"
            }
          />
        </FormField>
        <div className="grid grid-cols-2 gap-2.5">
          <FormField label="Content Kind" htmlFor="curated-kind">
            <Select
              id="curated-kind"
              value={kind}
              onValueChange={setKind}
              options={CURATED_KIND_OPTIONS}
              fullWidth
            />
          </FormField>
          <FormField label="Priority" htmlFor="curated-priority">
            <Input
              id="curated-priority"
              type="number"
              value={priority}
              onChange={(e) => setPriority(e.target.value)}
            />
          </FormField>
        </div>
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="accent"
            size="sm"
            data-testid="curated-list-save-btn"
            disabled={
              !name.trim() || !externalRef.trim() || createList.isPending
            }
            onClick={() => createList.mutate()}
          >
            Add List
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

function ConfigureEmbeddingsDialog({
  status,
  onClose,
}: {
  status: EmbeddingStatus;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const initialPreset = EMBEDDING_MODEL_PRESETS.some(
    (p) => p.value === status.model && p.value !== "custom",
  )
    ? status.model
    : "custom";
  const [preset, setPreset] = useState(initialPreset);
  const [endpointUrl, setEndpointUrl] = useState(status.endpointUrl);
  const [model, setModel] = useState(status.model);
  const [apiKey, setApiKey] = useState("");

  const saveConfig = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.PUT("/ai/embeddings/config", {
        body: {
          enabled: true,
          endpointUrl: endpointUrl.trim(),
          model: model.trim(),
          apiKey: apiKey.trim() || undefined,
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: () => {
      toast.success("Saved local AI embedding configuration");
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["embedding-status"] });
      void queryClient.invalidateQueries({ queryKey: ["discover-explore"] });
      void queryClient.invalidateQueries({ queryKey: ["vibe-search"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="Configure Local AI Embeddings"
      description="Connect an OpenAI-compatible /v1/embeddings server (llama-server, Ollama, or remote API)."
    >
      <div className="space-y-3">
        <FormField label="Model Preset" htmlFor="embedding-preset">
          <Select
            id="embedding-preset"
            value={preset}
            onValueChange={(val) => {
              setPreset(val);
              if (val !== "custom") setModel(val);
            }}
            options={EMBEDDING_MODEL_PRESETS}
            fullWidth
          />
        </FormField>
        <FormField label="Endpoint URL" htmlFor="embedding-endpoint">
          <Input
            id="embedding-endpoint"
            data-testid="embedding-endpoint-input"
            mono
            value={endpointUrl}
            onChange={(e) => setEndpointUrl(e.target.value)}
            placeholder="http://127.0.0.1:8080/v1/embeddings"
          />
        </FormField>
        <FormField label="Model ID" htmlFor="embedding-model">
          <Input
            id="embedding-model"
            data-testid="embedding-model-input"
            mono
            value={model}
            onChange={(e) => {
              const next = e.target.value;
              setModel(next);
              const matched = EMBEDDING_MODEL_PRESETS.some(
                (p) => p.value === next && p.value !== "custom",
              );
              setPreset(matched ? next : "custom");
            }}
            placeholder="embeddinggemma-300m"
          />
        </FormField>
        <FormField label="API Key (optional)" htmlFor="embedding-apikey">
          <Input
            id="embedding-apikey"
            data-testid="embedding-apikey-input"
            type="password"
            mono
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder="Optional Bearer token (leave blank for local llama.cpp)"
          />
        </FormField>
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="accent"
            size="sm"
            data-testid="embedding-save-btn"
            disabled={
              !endpointUrl.trim() || !model.trim() || saveConfig.isPending
            }
            onClick={() => saveConfig.mutate()}
          >
            Save &amp; Enable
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
  const [testingDiscovery, setTestingDiscovery] =
    useState<DiscoveryProviderKind | null>(null);

  const invalidateDiscoveryAll = () => {
    void queryClient.invalidateQueries({ queryKey: ["discovery-providers"] });
    void queryClient.invalidateQueries({ queryKey: ["curated-lists"] });
    void queryClient.invalidateQueries({ queryKey: ["discover-explore"] });
    void queryClient.invalidateQueries({ queryKey: ["release-calendar"] });
  };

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

  const { data: discoveryProviders = [], isLoading: providersLoading } =
    useQuery({
      queryKey: ["discovery-providers"],
      queryFn: async () => {
        const { data } = await api.GET("/discovery/providers");
        return data?.items ?? [];
      },
    });

  const { data: curatedLists = [], isLoading: listsLoading } = useQuery({
    queryKey: ["curated-lists"],
    queryFn: async () => {
      const { data } = await api.GET("/discovery/lists");
      return data?.items ?? [];
    },
  });

  const { data: catalogSyncStatus, isLoading: catalogSyncLoading } = useQuery({
    queryKey: ["catalog-sync-status"],
    queryFn: async () => {
      const { data } = await api.GET("/catalog/sync/status");
      return data ?? null;
    },
    refetchInterval: (query) => (query.state.data?.syncing ? 2000 : false),
  });

  const { data: embeddingStatus, isLoading: embeddingsLoading } = useQuery({
    queryKey: ["embedding-status"],
    queryFn: async () => {
      const { data } = await api.GET("/ai/embeddings/status");
      return data ?? null;
    },
    refetchInterval: (query) => (query.state.data?.indexing ? 2000 : false),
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

  const toggleDiscoveryProvider = useMutation({
    mutationFn: async ({
      provider,
      enabled,
    }: {
      provider: DiscoveryProviderKind;
      enabled: boolean;
    }) => {
      const { error } = await api.PUT("/discovery/providers/{provider}", {
        params: { path: { provider } },
        body: { enabled },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: invalidateDiscoveryAll,
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const testDiscoveryProvider = useMutation({
    mutationFn: async (provider: DiscoveryProviderKind) => {
      setTestingDiscovery(provider);
      const { data, error } = await api.POST(
        "/discovery/providers/{provider}/test",
        { params: { path: { provider } } },
      );
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: (res) => {
      if (res.ok) {
        toast.success(res.message || `Provider reachable (${res.status})`);
      } else {
        toast.error(res.message || "Provider test failed");
      }
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
    onSettled: () => setTestingDiscovery(null),
  });

  const toggleCuratedList = useMutation({
    mutationFn: async ({ id, enabled }: { id: string; enabled: boolean }) => {
      const { error } = await api.PATCH("/discovery/lists/{listId}", {
        params: { path: { listId: id } },
        body: { enabled },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: invalidateDiscoveryAll,
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const deleteCuratedList = useMutation({
    mutationFn: async (id: string) => {
      const { error } = await api.DELETE("/discovery/lists/{listId}", {
        params: { path: { listId: id } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Curated list removed");
      invalidateDiscoveryAll();
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const toggleEmbeddings = useMutation({
    mutationFn: async (enabled: boolean) => {
      const { error } = await api.PUT("/ai/embeddings/config", {
        body: { enabled },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["embedding-status"] });
      void queryClient.invalidateQueries({ queryKey: ["discover-explore"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const testEmbeddings = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/ai/embeddings/test");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: (res) => {
      if (res.ok) {
        toast.success(
          res.message ||
            `Embedding server ready (${res.dimensions ?? "?"}d, ${res.latencyMs ?? 0} ms)`,
        );
      } else {
        toast.error(res.message || "Embedding connection test failed");
      }
      void queryClient.invalidateQueries({ queryKey: ["embedding-status"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const reindexEmbeddings = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/ai/embeddings/reindex");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: () => {
      toast.success("Semantic re-index started");
      void queryClient.invalidateQueries({ queryKey: ["embedding-status"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const triggerCatalogSync = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/catalog/sync");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: () => {
      toast.success("Local catalog sync queued");
      void queryClient.invalidateQueries({ queryKey: ["catalog-sync-status"] });
      void queryClient.invalidateQueries({ queryKey: ["discover-explore"] });
      void queryClient.invalidateQueries({ queryKey: ["release-calendar"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const pageLoading =
    isLoading ||
    debridLoading ||
    providersLoading ||
    listsLoading ||
    catalogSyncLoading ||
    embeddingsLoading;

  return (
    <div className="p-6 sm:p-10 space-y-8">
      <PageHeader
        icon={Server}
        title="Sources & Add-ons"
        subtitle="Stremio manifests, multi-debrid accounts, discovery providers, and curated shelves"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {isAdmin && (
              <Button
                variant="surface"
                size="sm"
                data-testid="add-debrid-btn"
                onClick={() => setActiveDialog({ kind: "debrid" })}
              >
                <Key className="w-4 h-4" /> Add Debrid
              </Button>
            )}
            <Button
              variant="accent"
              size="sm"
              data-testid="install-addon-btn"
              onClick={() => setActiveDialog({ kind: "addon" })}
            >
              <Plus className="w-4 h-4" /> Install Add-on
            </Button>
          </div>
        }
      />

      {pageLoading ? (
        <div className="space-y-8">
          {(["grp-1", "grp-2", "grp-3"] as const).map((grp) => (
            <div key={grp} className="space-y-3">
              <div className="h-5 w-44 rounded aether-skeleton" />
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                {(["c-1", "c-2"] as const).map((ck) => (
                  <Surface
                    key={`${grp}-${ck}`}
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
                    <div className="pt-2 border-t border-line-subtle flex items-center justify-between">
                      <div className="h-[15px] w-32 rounded aether-skeleton" />
                      <div className="h-6 w-28 rounded-xl aether-skeleton" />
                    </div>
                  </Surface>
                ))}
              </div>
            </div>
          ))}
        </div>
      ) : (
        <>
          {/* Local Catalog Sync */}
          <section className="space-y-3" data-testid="local-catalog-section">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-sm font-semibold">
                Local Catalog (aether-catalog)
              </h2>
              <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                Synced metadata, 10 shelves, release calendar &amp; 768-D
                vectors
              </span>
            </div>

            {catalogSyncStatus &&
              (() => {
                const catTone = catalogSyncStatus.syncing
                  ? "info"
                  : catalogSyncStatus.itemCount > 0
                    ? "success"
                    : "warning";
                const catLabel = catalogSyncStatus.syncing
                  ? "Syncing…"
                  : catalogSyncStatus.itemCount > 0
                    ? "Synced"
                    : "Pending Sync";
                return (
                  <Surface
                    variant="card"
                    radius="2xl"
                    padding="md"
                    className="space-y-4"
                  >
                    <div className="flex items-start justify-between gap-4">
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-9 h-9 rounded-xl bg-success-soft text-success flex items-center justify-center shrink-0">
                          <Database className="w-4 h-4" />
                        </div>
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-sm font-semibold">
                              Rolling Catalog Snapshot
                            </span>
                            <Badge tone={catTone} shape="tag" mono>
                              {catLabel}
                            </Badge>
                            {catalogSyncStatus.epoch && (
                              <Badge tone="neutral" shape="tag" mono>
                                {catalogSyncStatus.epoch}
                              </Badge>
                            )}
                            {catalogSyncStatus.dimensions > 0 && (
                              <Badge tone="neutral" shape="tag" mono>
                                {catalogSyncStatus.dimensions}d
                              </Badge>
                            )}
                          </div>
                          <div className="font-mono tabular-nums text-[10px] text-ink-faint truncate mt-1">
                            {catalogSyncStatus.itemCount.toLocaleString()} items
                            · {catalogSyncStatus.shelfCount} shelves ·{" "}
                            {catalogSyncStatus.calendarCount} calendar slots
                            {catalogSyncStatus.lastSyncedAt
                              ? ` · Last synced ${new Date(catalogSyncStatus.lastSyncedAt).toLocaleString()}`
                              : ""}
                          </div>
                        </div>
                      </div>
                      {isAdmin && (
                        <Button
                          variant="surface"
                          size="xs"
                          data-testid="catalog-sync-btn"
                          disabled={
                            catalogSyncStatus.syncing ||
                            triggerCatalogSync.isPending
                          }
                          onClick={() => triggerCatalogSync.mutate()}
                        >
                          <ArrowsRotateRight className="w-3.5 h-3.5" />
                          <SwapLabel
                            active={
                              catalogSyncStatus.syncing
                                ? "Syncing…"
                                : "Sync Now"
                            }
                            options={["Sync Now", "Syncing…"]}
                          />
                        </Button>
                      )}
                    </div>
                  </Surface>
                );
              })()}
          </section>

          {/* Stremio Add-ons */}
          <section className="space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold">Stremio Add-ons</h2>
              <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                {addons.length} installed
              </span>
            </div>

            {addons.length === 0 ? (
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
                    {(addon.resources.length > 0 ||
                      addon.catalogs.length > 0) && (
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
                            {addon.catalogs.length === 1
                              ? "catalog"
                              : "catalogs"}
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
                {debridAccounts.length} configured · Encrypted at rest ·
                Priority failover
              </span>
            </div>

            {debridAccounts.length === 0 ? (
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
                              active={
                                testingId === acct.id ? "Testing…" : "Test"
                              }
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

          {/* Discovery Providers */}
          <section className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-sm font-semibold">Discovery Providers</h2>
              <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                Live metadata, seasonal anime, lists &amp; release calendar
              </span>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              {discoveryProviders.map((p) => {
                const meta = DISCOVERY_PROVIDER_META[p.provider];
                const badgeTone = !p.enabled
                  ? "neutral"
                  : p.fromEnv
                    ? "info"
                    : p.configured
                      ? "success"
                      : "warning";
                const badgeLabel = !p.enabled
                  ? "Disabled"
                  : p.fromEnv
                    ? "Env Key"
                    : p.configured
                      ? "Active"
                      : "Key Required";

                return (
                  <Surface
                    key={p.provider}
                    variant="card"
                    radius="2xl"
                    padding="md"
                    className="space-y-4"
                  >
                    <div className="flex items-start justify-between gap-4">
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-9 h-9 rounded-xl bg-info-soft text-info flex items-center justify-center shrink-0">
                          <Globe className="w-4 h-4" />
                        </div>
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-sm font-semibold">
                              {meta.name}
                            </span>
                            <Badge tone={badgeTone} shape="tag" mono>
                              {badgeLabel}
                            </Badge>
                          </div>
                          <p className="text-[11px] text-ink-muted mt-0.5 line-clamp-1">
                            {meta.description}
                          </p>
                        </div>
                      </div>
                      {isAdmin ? (
                        <Switch
                          checked={p.enabled}
                          ariaLabel={`Toggle ${meta.name}`}
                          onCheckedChange={(enabled) =>
                            toggleDiscoveryProvider.mutate({
                              provider: p.provider,
                              enabled,
                            })
                          }
                        />
                      ) : (
                        <Badge tone={badgeTone} shape="pill" mono>
                          {badgeLabel}
                        </Badge>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-line-subtle">
                      <span className="font-mono tabular-nums text-[10px] text-ink-subtle">
                        {p.keyPreview
                          ? `Key: ${p.keyPreview}`
                          : p.requiresKey
                            ? "No API key stored"
                            : "Public GraphQL"}
                      </span>
                      {isAdmin && (
                        <div className="flex items-center gap-2">
                          {p.requiresKey && (
                            <Button
                              variant="surface"
                              size="xs"
                              data-testid={`configure-provider-${p.provider}`}
                              onClick={() =>
                                setActiveDialog({
                                  kind: "discovery-key",
                                  provider: p.provider,
                                })
                              }
                            >
                              <Key className="w-3.5 h-3.5" /> Configure Key
                            </Button>
                          )}
                          <Button
                            variant="surface"
                            size="xs"
                            disabled={
                              testingDiscovery === p.provider ||
                              (p.requiresKey && !p.configured)
                            }
                            onClick={() =>
                              testDiscoveryProvider.mutate(p.provider)
                            }
                          >
                            <SwapLabel
                              active={
                                testingDiscovery === p.provider
                                  ? "Testing…"
                                  : "Test"
                              }
                              options={["Test", "Testing…"]}
                            />
                          </Button>
                        </div>
                      )}
                    </div>
                  </Surface>
                );
              })}
            </div>
          </section>

          {/* Curated Shelves (MDBList & Trakt) */}
          <section className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-sm font-semibold">
                  Curated Shelves (MDBList &amp; Trakt)
                </h2>
                <p className="font-mono tabular-nums text-[11px] text-ink-subtle mt-0.5">
                  {curatedLists.length} configured
                </p>
              </div>
              {isAdmin && (
                <Button
                  variant="surface"
                  size="sm"
                  data-testid="add-curated-list-btn"
                  onClick={() => setActiveDialog({ kind: "curated-list" })}
                >
                  <Plus className="w-4 h-4" /> Add Curated List
                </Button>
              )}
            </div>

            {curatedLists.length === 0 ? (
              <EmptyState
                icon={ListUl}
                message="No curated lists configured. Add Trakt presets like trending/movies or MDBList URLs to display custom shelves in Discover."
              />
            ) : (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                {curatedLists.map((list) => (
                  <Surface
                    key={list.id}
                    variant="card"
                    radius="2xl"
                    padding="md"
                    className="space-y-4"
                  >
                    <div className="flex items-start justify-between gap-4">
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="text-sm font-semibold truncate">
                            {list.name}
                          </span>
                          <Badge tone="neutral" shape="tag">
                            {list.provider === "trakt" ? "Trakt" : "MDBList"}
                          </Badge>
                          <Badge tone="info" shape="tag" mono>
                            {list.kind}
                          </Badge>
                        </div>
                        <div className="font-mono text-[10px] text-ink-faint truncate mt-1">
                          {list.externalRef}
                        </div>
                      </div>
                      {isAdmin ? (
                        <Switch
                          checked={list.enabled}
                          ariaLabel={`Toggle ${list.name}`}
                          onCheckedChange={(enabled) =>
                            toggleCuratedList.mutate({ id: list.id, enabled })
                          }
                        />
                      ) : (
                        <Badge
                          tone={list.enabled ? "success" : "neutral"}
                          shape="pill"
                          mono
                        >
                          {list.enabled ? "Enabled" : "Paused"}
                        </Badge>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-line-subtle">
                      <span className="font-mono tabular-nums text-[10px] text-ink-subtle">
                        Priority #{list.priority}
                      </span>
                      {isAdmin && (
                        <HoldToConfirmButton
                          disabled={deleteCuratedList.isPending}
                          onConfirm={() => deleteCuratedList.mutate(list.id)}
                          hint="Hold to remove curated list"
                        >
                          <TrashBin className="w-3.5 h-3.5" /> Hold to Remove
                        </HoldToConfirmButton>
                      )}
                    </div>
                  </Surface>
                ))}
              </div>
            )}
          </section>

          {/* Local AI & Semantic Search */}
          <section className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-sm font-semibold">
                Local AI &amp; Semantic Search (llama.cpp)
              </h2>
              <span className="font-mono tabular-nums text-[11px] text-ink-subtle">
                Optional · Vibe Search &amp; Multi-Cluster For You
              </span>
            </div>

            {embeddingStatus &&
              (() => {
                const pct =
                  embeddingStatus.totalMediaCount > 0
                    ? Math.min(
                        100,
                        Math.round(
                          (embeddingStatus.indexedCount /
                            embeddingStatus.totalMediaCount) *
                            100,
                        ),
                      )
                    : 0;
                const statusTone = embeddingStatus.indexing
                  ? "info"
                  : embeddingStatus.enabled
                    ? embeddingStatus.fromEnv
                      ? "info"
                      : "success"
                    : "neutral";
                const statusLabel = embeddingStatus.indexing
                  ? "Indexing…"
                  : embeddingStatus.enabled
                    ? embeddingStatus.fromEnv
                      ? "Env Config"
                      : "Active"
                    : "Disabled";

                return (
                  <Surface
                    variant="card"
                    radius="2xl"
                    padding="md"
                    className="space-y-4"
                  >
                    <div className="flex items-start justify-between gap-4">
                      <div className="flex items-center gap-3 min-w-0">
                        <div className="w-9 h-9 rounded-xl bg-info-soft text-info flex items-center justify-center shrink-0">
                          <Cpu className="w-4 h-4" />
                        </div>
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-sm font-semibold">
                              Semantic Embeddings
                            </span>
                            <Badge tone={statusTone} shape="tag" mono>
                              {statusLabel}
                            </Badge>
                            <Badge tone="neutral" shape="tag" mono>
                              {embeddingStatus.model}
                            </Badge>
                            {embeddingStatus.dimensions > 0 && (
                              <Badge tone="neutral" shape="tag" mono>
                                {embeddingStatus.dimensions}d
                              </Badge>
                            )}
                          </div>
                          <div className="font-mono text-[10px] text-ink-faint truncate mt-1">
                            {embeddingStatus.endpointUrl}
                            {embeddingStatus.keyPreview
                              ? ` · Key: ${embeddingStatus.keyPreview}`
                              : ""}
                          </div>
                        </div>
                      </div>
                      {isAdmin ? (
                        <Switch
                          checked={embeddingStatus.enabled}
                          ariaLabel="Toggle Local Embeddings"
                          onCheckedChange={(enabled) =>
                            toggleEmbeddings.mutate(enabled)
                          }
                        />
                      ) : (
                        <Badge tone={statusTone} shape="pill" mono>
                          {statusLabel}
                        </Badge>
                      )}
                    </div>

                    <div className="space-y-1.5">
                      <div className="flex items-center justify-between text-[11px]">
                        <span className="text-ink-muted">
                          Vector Index Coverage
                        </span>
                        <span className="font-mono tabular-nums text-ink-subtle">
                          {embeddingStatus.indexedCount} /{" "}
                          {embeddingStatus.totalMediaCount} titles ({pct}%)
                        </span>
                      </div>
                      <ProgressBar
                        value={pct}
                        size="md"
                        ariaLabel="Vector index coverage"
                      />
                      {embeddingStatus.lastError && (
                        <p className="text-xs text-danger">
                          {embeddingStatus.lastError}
                        </p>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-line-subtle">
                      <span className="font-mono text-[10px] text-ink-subtle">
                        OpenAI-compatible /v1/embeddings (llama-server, Ollama)
                        · Stored in Postgres pgvector halfvec + VectorChord
                      </span>
                      {isAdmin && (
                        <div className="flex flex-wrap items-center gap-2">
                          <Button
                            variant="surface"
                            size="xs"
                            data-testid="configure-embeddings-btn"
                            onClick={() =>
                              setActiveDialog({ kind: "embeddings" })
                            }
                          >
                            Configure
                          </Button>
                          <Button
                            variant="surface"
                            size="xs"
                            disabled={testEmbeddings.isPending}
                            onClick={() => testEmbeddings.mutate()}
                          >
                            <SwapLabel
                              active={
                                testEmbeddings.isPending ? "Testing…" : "Test"
                              }
                              options={["Test", "Testing…"]}
                            />
                          </Button>
                          <Button
                            variant="accent"
                            size="xs"
                            disabled={
                              !embeddingStatus.enabled ||
                              embeddingStatus.indexing ||
                              reindexEmbeddings.isPending
                            }
                            onClick={() => reindexEmbeddings.mutate()}
                          >
                            <ArrowsRotateRight className="w-3.5 h-3.5" />
                            <SwapLabel
                              active={
                                embeddingStatus.indexing
                                  ? "Indexing…"
                                  : "Re-index"
                              }
                              options={["Re-index", "Indexing…"]}
                            />
                          </Button>
                        </div>
                      )}
                    </div>
                  </Surface>
                );
              })()}
          </section>
        </>
      )}

      {activeDialog?.kind === "addon" && (
        <InstallAddonDialog onClose={() => setActiveDialog(null)} />
      )}
      {activeDialog?.kind === "debrid" && (
        <AddDebridDialog onClose={() => setActiveDialog(null)} />
      )}
      {activeDialog?.kind === "discovery-key" && (
        <ConfigureDiscoveryKeyDialog
          provider={activeDialog.provider}
          onClose={() => setActiveDialog(null)}
        />
      )}
      {activeDialog?.kind === "curated-list" && (
        <AddCuratedListDialog onClose={() => setActiveDialog(null)} />
      )}
      {activeDialog?.kind === "embeddings" && embeddingStatus && (
        <ConfigureEmbeddingsDialog
          status={embeddingStatus}
          onClose={() => setActiveDialog(null)}
        />
      )}
    </div>
  );
}
