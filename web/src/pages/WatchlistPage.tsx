import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Bookmark, Plus, TrashBin } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage, type MediaItem } from "@/api/client";
import { appStore } from "@/state/store";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { PosterCard } from "@/components/media/PosterCard";
import {
  AmoledDialog,
  Button,
  Input,
  Select,
} from "@/components/ui/primitives";

export function WatchlistPage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const accent = useStore(appStore, (s) => s.accent);
  const { launchMedia } = usePlaybackLauncher();

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [kind, setKind] = useState<"custom" | "smart" | "watchlist">("custom");
  const [description, setDescription] = useState("");

  const { data: collections = [], isLoading } = useQuery({
    queryKey: ["collections"],
    queryFn: async () => {
      const { data } = await api.GET("/collections");
      return data?.items ?? [];
    },
  });

  const activeCol =
    collections.find((c) => c.id === selectedId) ?? collections[0] ?? null;

  const { data: detail } = useQuery({
    queryKey: ["collections", activeCol?.id],
    queryFn: async () => {
      if (!activeCol) return null;
      const { data } = await api.GET("/collections/{collectionId}", {
        params: { path: { collectionId: activeCol.id } },
      });
      return data ?? null;
    },
    enabled: !!activeCol?.id,
  });

  const createCollection = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST("/collections", {
        body: {
          name: name.trim(),
          kind,
          description: description.trim() || undefined,
          rules: kind === "smart" ? { minRating: 7.5, limit: 24 } : undefined,
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: (created) => {
      toast.success(`Collection "${created.name}" created`);
      setCreateOpen(false);
      setName("");
      setDescription("");
      setSelectedId(created.id);
      void queryClient.invalidateQueries({ queryKey: ["collections"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const deleteCollection = useMutation({
    mutationFn: async (id: string) => {
      const { error } = await api.DELETE("/collections/{collectionId}", {
        params: { path: { collectionId: id } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      toast.success("Collection deleted");
      setSelectedId(null);
      void queryClient.invalidateQueries({ queryKey: ["collections"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  const openMedia = (item: MediaItem) => {
    void navigate({
      to: item.kind === "series" ? "/series/$mediaId" : "/movie/$mediaId",
      params: { mediaId: item.id },
    });
  };

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
            <Bookmark className="w-5 h-5" style={{ color: accent }} /> Watchlist
            &amp; Collections
          </h1>
          <p className="text-xs text-white/45 mt-1">
            Personal watchlists, curated collections, and smart rule-based
            shelves
          </p>
        </div>
        <Button
          variant="accent"
          accentBg={accent}
          size="sm"
          data-testid="new-collection-btn"
          onClick={() => setCreateOpen(true)}
        >
          <Plus className="w-4 h-4" /> New Collection
        </Button>
      </div>

      {/* Collection Tabs */}
      <div className="flex flex-wrap items-center gap-2">
        {collections.map((col) => {
          const active = activeCol?.id === col.id;
          return (
            <button
              key={col.id}
              type="button"
              onClick={() => setSelectedId(col.id)}
              style={
                active ? { backgroundColor: accent, color: "#000" } : undefined
              }
              className={`px-4 py-1.5 rounded-full text-xs font-semibold border transition-all cursor-pointer ${
                active
                  ? "border-transparent"
                  : "bg-[#09090B] border-white/[0.09] text-white/65 hover:text-white"
              }`}
            >
              {col.name}{" "}
              <span className="font-mono text-[10px] opacity-60 ml-1">
                {col.itemCount}
              </span>
            </button>
          );
        })}
      </div>

      {isLoading ? (
        <div className="h-40 rounded-3xl bg-[#09090B] animate-pulse" />
      ) : !activeCol ? (
        <div className="p-12 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center space-y-3">
          <p className="text-xs text-white/45">No collections created yet.</p>
          <Button variant="glass" size="sm" onClick={() => setCreateOpen(true)}>
            Create your first collection
          </Button>
        </div>
      ) : (
        <div className="space-y-4">
          <div className="p-4 rounded-2xl bg-[#09090B] border border-white/[0.08] flex items-center justify-between gap-4">
            <div>
              <div className="text-sm font-semibold">{activeCol.name}</div>
              <div className="font-mono text-[10px] text-white/45 uppercase">
                {activeCol.kind} · {detail?.items.length ?? activeCol.itemCount}{" "}
                items
                {activeCol.description ? ` · ${activeCol.description}` : ""}
              </div>
            </div>
            <Button
              variant="danger"
              size="xs"
              onClick={() => deleteCollection.mutate(activeCol.id)}
            >
              <TrashBin className="w-3.5 h-3.5" /> Delete
            </Button>
          </div>

          {(detail?.items ?? []).length === 0 ? (
            <div className="p-10 rounded-3xl bg-[#09090B] border border-white/[0.08] text-center text-xs text-white/45">
              This collection is empty. Bookmark titles from Home or Media
              Details to add them here.
            </div>
          ) : (
            <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
              {(detail?.items ?? []).map((item) => (
                <PosterCard
                  key={item.id}
                  item={item}
                  onOpen={openMedia}
                  onPlay={(m) => void launchMedia(m)}
                />
              ))}
            </div>
          )}
        </div>
      )}

      <AmoledDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title="New Collection"
        description="Organize movies and series into custom shelves or smart rule collections."
      >
        <div className="space-y-3">
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="col-name">
              Name
            </label>
            <Input
              id="col-name"
              data-testid="collection-name-input"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="4K Sci-Fi Classics"
            />
          </div>
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="col-kind">
              Kind
            </label>
            <Select
              id="col-kind"
              value={kind}
              onChange={(e) =>
                setKind(e.target.value as "custom" | "smart" | "watchlist")
              }
              className="w-full"
            >
              <option value="custom">Custom Collection</option>
              <option value="watchlist">Watchlist</option>
              <option value="smart">Smart Collection (Rating 7.5+)</option>
            </Select>
          </div>
          <div className="space-y-1">
            <label className="text-[11px] text-white/60" htmlFor="col-desc">
              Description (optional)
            </label>
            <Input
              id="col-desc"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Curated HDR favorites"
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
              data-testid="collection-save-btn"
              disabled={!name.trim() || createCollection.isPending}
              onClick={() => createCollection.mutate()}
            >
              Create
            </Button>
          </div>
        </div>
      </AmoledDialog>
    </div>
  );
}
