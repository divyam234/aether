import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import {
  ArrowsRotateRight,
  Folder,
  FolderPlus,
  Pencil,
  TrashBin,
} from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage, type Library } from "@/api/client";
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
  StatusPill,
  Surface,
  Switch,
  Textarea,
} from "@/components/ui/primitives";

type LibraryKind = "movies" | "series" | "anime" | "mixed";

const LIBRARY_KIND_OPTIONS = [
  { value: "movies", label: "Movies" },
  { value: "series", label: "TV Series" },
  { value: "anime", label: "Anime" },
  { value: "mixed", label: "Mixed" },
] as const;

type LibraryDialogState =
  { kind: "create" } | { kind: "edit"; library: Library } | null;

function LibraryFormDialog({
  editingLib,
  onClose,
}: {
  editingLib: Library | null;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState(editingLib?.name ?? "");
  const [kind, setKind] = useState<LibraryKind>(editingLib?.kind ?? "movies");
  const [pathsText, setPathsText] = useState(
    editingLib ? editingLib.paths.join("\n") : "",
  );
  const [autoScan, setAutoScan] = useState(editingLib?.autoScan ?? true);

  const saveLibrary = useMutation({
    mutationFn: async () => {
      const paths = pathsText
        .split("\n")
        .map((p) => p.trim())
        .filter(Boolean);
      if (paths.length === 0) throw new Error("Enter at least one folder path");

      if (editingLib) {
        const { error } = await api.PATCH("/libraries/{libraryId}", {
          params: { path: { libraryId: editingLib.id } },
          body: { name: name.trim(), paths, autoScan },
        });
        if (error) throw new Error(extractErrorMessage(error));
        return `Library "${name.trim()}" updated`;
      }

      const { data, error } = await api.POST("/libraries", {
        body: { name: name.trim(), kind, paths, autoScan },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return `Library "${data.name}" created`;
    },
    onSuccess: (message) => {
      toast.success(message);
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["libraries"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={editingLib ? `Edit ${editingLib.name}` : "Add Media Library"}
      description="Point AETHER at one or more local directories on the server."
    >
      <div className="space-y-3">
        <FormField label="Library Name" htmlFor="lib-name">
          <Input
            id="lib-name"
            data-testid="library-name-input"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="4K Movies"
          />
        </FormField>
        <FormField label="Content Type" htmlFor="lib-kind">
          <Select
            id="lib-kind"
            value={kind}
            onValueChange={setKind}
            options={LIBRARY_KIND_OPTIONS}
            fullWidth
          />
        </FormField>
        <FormField label="Directory Paths (one per line)" htmlFor="lib-paths">
          <Textarea
            id="lib-paths"
            data-testid="library-paths-input"
            mono
            rows={3}
            value={pathsText}
            onChange={(e) => setPathsText(e.target.value)}
            placeholder="/media/movies"
          />
        </FormField>
        <div className="flex items-center justify-between">
          <span className="text-xs text-ink-secondary">
            Auto-scan on changes
          </span>
          <Switch
            checked={autoScan}
            onCheckedChange={setAutoScan}
            ariaLabel="Auto scan"
          />
        </div>
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="accent"
            size="sm"
            data-testid="library-save-btn"
            disabled={
              !name.trim() || !pathsText.trim() || saveLibrary.isPending
            }
            onClick={() => saveLibrary.mutate()}
          >
            {editingLib ? "Save Changes" : "Create Library"}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

export function LibraryMgmtPage() {
  const queryClient = useQueryClient();
  const activeScanMessage = useStore(appStore, (s) => s.activeScanMessage);
  const [dialogState, setDialogState] = useState<LibraryDialogState>(null);

  const { data: libraries = [], isLoading } = useQuery({
    queryKey: ["libraries"],
    queryFn: async () => {
      const { data } = await api.GET("/libraries");
      return data?.items ?? [];
    },
  });

  const triggerScan = useMutation({
    mutationFn: async (libraryId: string) => {
      const { data, error } = await api.POST("/libraries/{libraryId}/scan", {
        params: { path: { libraryId } },
      });
      if (error) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: () => {
      toast.success("Library scan job queued");
      void queryClient.invalidateQueries({ queryKey: ["server", "jobs"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const deleteLibrary = useMutation({
    mutationFn: async (libraryId: string) => {
      const { error } = await api.DELETE("/libraries/{libraryId}", {
        params: { path: { libraryId } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Library deleted");
      void queryClient.invalidateQueries({ queryKey: ["libraries"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        icon={Folder}
        title="Library Management"
        subtitle="Configure local media folders, auto-scan watchers, and RiverPro ingestion jobs"
        actions={
          <Button
            variant="accent"
            size="sm"
            data-testid="add-library-btn"
            onClick={() => setDialogState({ kind: "create" })}
          >
            <FolderPlus className="w-4 h-4" /> Add Library
          </Button>
        }
      />

      {activeScanMessage && (
        <div className="fixed bottom-24 md:bottom-6 right-6 z-30 max-w-sm">
          <StatusPill
            status="info"
            fullWidth
            className="px-4 py-3 rounded-2xl text-xs shadow-popover backdrop-blur-xl"
          >
            {activeScanMessage}
          </StatusPill>
        </div>
      )}

      {isLoading ? (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {(["lib-sk-1", "lib-sk-2"] as const).map((key) => (
            <Surface
              key={key}
              variant="card"
              radius="3xl"
              padding="md"
              className="space-y-4"
            >
              <div className="space-y-1.5">
                <div className="h-5 w-32 rounded aether-skeleton" />
                <div className="h-[15px] w-48 rounded aether-skeleton" />
              </div>
              <div className="h-7 w-full rounded-xl aether-skeleton" />
              <div className="pt-2 border-t border-line-subtle flex items-center justify-between">
                <div className="h-6 w-20 rounded-full aether-skeleton" />
                <div className="h-6 w-28 rounded-xl aether-skeleton" />
              </div>
            </Surface>
          ))}
        </div>
      ) : libraries.length === 0 ? (
        <EmptyState
          message="No media libraries configured yet."
          action={
            <Button
              variant="glass"
              size="sm"
              onClick={() => setDialogState({ kind: "create" })}
            >
              Add your first media folder
            </Button>
          }
        />
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {libraries.map((lib) => (
            <Surface
              key={lib.id}
              variant="card"
              radius="3xl"
              padding="md"
              className="space-y-4"
            >
              <div className="flex items-start justify-between gap-3">
                <div>
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-semibold">{lib.name}</span>
                    <Badge
                      tone="neutral"
                      shape="tag"
                      mono
                      className="uppercase"
                    >
                      {lib.kind}
                    </Badge>
                  </div>
                  <div className="font-mono tabular-nums text-[10px] text-ink-faint mt-1">
                    {lib.autoScan ? "Auto-scan enabled" : "Manual scan only"}
                    {lib.lastScannedAt
                      ? ` · Last scan ${new Date(lib.lastScannedAt).toLocaleString()}`
                      : " · Never scanned"}
                  </div>
                </div>
              </div>

              <div className="space-y-1">
                {lib.paths.map((p) => (
                  <Surface
                    key={p}
                    variant="inset"
                    radius="xl"
                    padding="none"
                    className="px-3 py-1.5 font-mono text-[11px] text-ink-secondary truncate"
                  >
                    {p}
                  </Surface>
                ))}
              </div>

              <div className="flex items-center justify-between pt-2 border-t border-line-subtle">
                <div className="flex items-center gap-2">
                  <Button
                    variant="glass"
                    size="xs"
                    disabled={triggerScan.isPending}
                    onClick={() => triggerScan.mutate(lib.id)}
                  >
                    <ArrowsRotateRight className="w-3.5 h-3.5" /> Scan Now
                  </Button>
                  <Button
                    variant="ghost"
                    size="xs"
                    onClick={() =>
                      setDialogState({ kind: "edit", library: lib })
                    }
                  >
                    <Pencil className="w-3.5 h-3.5" /> Edit
                  </Button>
                </div>
                <HoldToConfirmButton
                  disabled={deleteLibrary.isPending}
                  onConfirm={() => deleteLibrary.mutate(lib.id)}
                  hint="Hold to delete library"
                >
                  <TrashBin className="w-3.5 h-3.5" /> Hold to Delete
                </HoldToConfirmButton>
              </div>
            </Surface>
          ))}
        </div>
      )}

      {dialogState && (
        <LibraryFormDialog
          key={dialogState.kind === "edit" ? dialogState.library.id : "create"}
          editingLib={dialogState.kind === "edit" ? dialogState.library : null}
          onClose={() => setDialogState(null)}
        />
      )}
    </div>
  );
}
