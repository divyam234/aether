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
  AmoledDialog,
  AmoledSwitch,
  Button,
  Input,
  Select,
} from "@/components/ui/primitives";

export function LibraryMgmtPage() {
  const queryClient = useQueryClient();
  const accent = useStore(appStore, (s) => s.accent);
  const activeScanMessage = useStore(appStore, (s) => s.activeScanMessage);

  const [createOpen, setCreateOpen] = useState(false);
  const [editingLib, setEditingLib] = useState<Library | null>(null);
  const [name, setName] = useState("");
  const [kind, setKind] = useState<"movies" | "series" | "anime" | "mixed">(
    "movies",
  );
  const [pathsText, setPathsText] = useState("");
  const [autoScan, setAutoScan] = useState(true);

  const { data: libraries = [], isLoading } = useQuery({
    queryKey: ["libraries"],
    queryFn: async () => {
      const { data } = await api.GET("/libraries");
      return data?.items ?? [];
    },
  });

  const createLibrary = useMutation({
    mutationFn: async () => {
      const paths = pathsText
        .split("\n")
        .map((p) => p.trim())
        .filter(Boolean);
      if (paths.length === 0) throw new Error("Enter at least one folder path");
      const { data, error } = await api.POST("/libraries", {
        body: { name: name.trim(), kind, paths, autoScan },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: (lib) => {
      toast.success(`Library "${lib.name}" created`);
      setCreateOpen(false);
      setName("");
      setPathsText("");
      void queryClient.invalidateQueries({ queryKey: ["libraries"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const updateLibrary = useMutation({
    mutationFn: async () => {
      if (!editingLib) return;
      const paths = pathsText
        .split("\n")
        .map((p) => p.trim())
        .filter(Boolean);
      if (paths.length === 0) throw new Error("Enter at least one folder path");
      const { error } = await api.PATCH("/libraries/{libraryId}", {
        params: { path: { libraryId: editingLib.id } },
        body: { name: name.trim(), paths, autoScan },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Library updated");
      setEditingLib(null);
      setCreateOpen(false);
      setName("");
      setPathsText("");
      void queryClient.invalidateQueries({ queryKey: ["libraries"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const openCreateDialog = () => {
    setEditingLib(null);
    setName("");
    setKind("movies");
    setPathsText("");
    setAutoScan(true);
    setCreateOpen(true);
  };

  const openEditDialog = (lib: Library) => {
    setEditingLib(lib);
    setName(lib.name);
    setKind(lib.kind);
    setPathsText(lib.paths.join("\n"));
    setAutoScan(lib.autoScan);
    setCreateOpen(true);
  };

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
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
            <Folder className="w-5 h-5" style={{ color: accent }} /> Library
            Management
          </h1>
          <p className="text-xs text-white/45 mt-1">
            Configure local media folders, auto-scan watchers, and RiverPro
            ingestion jobs
          </p>
        </div>
        <Button
          variant="accent"
          accentBg={accent}
          size="sm"
          data-testid="add-library-btn"
          onClick={openCreateDialog}
        >
          <FolderPlus className="w-4 h-4" /> Add Library
        </Button>
      </div>

      {activeScanMessage && (
        <div className="p-4 rounded-2xl bg-sky-500/10 border border-sky-400/25 flex items-center gap-3 text-xs text-sky-300 font-mono">
          <span className="w-2 h-2 rounded-full bg-sky-400 animate-pulse" />
          {activeScanMessage}
        </div>
      )}

      {isLoading ? (
        <div className="h-40 rounded-3xl bg-[#09090B] animate-pulse" />
      ) : libraries.length === 0 ? (
        <div className="p-12 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center space-y-3">
          <p className="text-xs text-white/45">
            No media libraries configured yet.
          </p>
          <Button variant="glass" size="sm" onClick={() => setCreateOpen(true)}>
            Add your first media folder
          </Button>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {libraries.map((lib) => (
            <div
              key={lib.id}
              className="p-5 rounded-3xl bg-[#09090B] border border-white/[0.09] space-y-4"
            >
              <div className="flex items-start justify-between gap-3">
                <div>
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-semibold">{lib.name}</span>
                    <span className="px-2 py-0.5 rounded-md bg-white/[0.07] font-mono text-[10px] uppercase text-white/70">
                      {lib.kind}
                    </span>
                  </div>
                  <div className="font-mono text-[10px] text-white/40 mt-1">
                    {lib.autoScan ? "Auto-scan enabled" : "Manual scan only"}
                    {lib.lastScannedAt
                      ? ` · Last scan ${new Date(lib.lastScannedAt).toLocaleString()}`
                      : " · Never scanned"}
                  </div>
                </div>
              </div>

              <div className="space-y-1">
                {lib.paths.map((p) => (
                  <div
                    key={p}
                    className="px-3 py-1.5 rounded-xl bg-black border border-white/[0.07] font-mono text-[11px] text-white/75 truncate"
                  >
                    {p}
                  </div>
                ))}
              </div>

              <div className="flex items-center justify-between pt-2 border-t border-white/[0.06]">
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
                    onClick={() => openEditDialog(lib)}
                  >
                    <Pencil className="w-3.5 h-3.5" /> Edit
                  </Button>
                </div>
                <Button
                  variant="danger"
                  size="xs"
                  onClick={() => deleteLibrary.mutate(lib.id)}
                >
                  <TrashBin className="w-3.5 h-3.5" /> Delete
                </Button>
              </div>
            </div>
          ))}
        </div>
      )}

      <AmoledDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title={editingLib ? `Edit ${editingLib.name}` : "Add Media Library"}
        description="Point AETHER at one or more local directories on the server."
      >
        <div className="space-y-3">
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="lib-name">
              Library Name
            </label>
            <Input
              id="lib-name"
              data-testid="library-name-input"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="4K Movies"
            />
          </div>
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="lib-kind">
              Content Type
            </label>
            <Select
              id="lib-kind"
              value={kind}
              onChange={(e) =>
                setKind(
                  e.target.value as "movies" | "series" | "anime" | "mixed",
                )
              }
              className="w-full"
            >
              <option value="movies">Movies</option>
              <option value="series">TV Series</option>
              <option value="anime">Anime</option>
              <option value="mixed">Mixed</option>
            </Select>
          </div>
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="lib-paths">
              Directory Paths (one per line)
            </label>
            <textarea
              id="lib-paths"
              data-testid="library-paths-input"
              rows={3}
              value={pathsText}
              onChange={(e) => setPathsText(e.target.value)}
              placeholder="/media/movies"
              className="w-full bg-black border border-white/[0.14] focus:border-white/40 rounded-xl px-3.5 py-2 font-mono text-xs text-white focus:outline-none"
            />
          </div>
          <div className="flex items-center justify-between">
            <span className="text-xs text-white/75">Auto-scan on changes</span>
            <AmoledSwitch
              checked={autoScan}
              onCheckedChange={setAutoScan}
              ariaLabel="Auto scan"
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
              data-testid="library-save-btn"
              disabled={
                !name.trim() ||
                !pathsText.trim() ||
                createLibrary.isPending ||
                updateLibrary.isPending
              }
              onClick={() =>
                editingLib ? updateLibrary.mutate() : createLibrary.mutate()
              }
            >
              {editingLib ? "Save Changes" : "Create Library"}
            </Button>
          </div>
        </div>
      </AmoledDialog>
    </div>
  );
}
