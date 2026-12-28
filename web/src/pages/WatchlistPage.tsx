import { useState } from "react";
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { Bookmark, Plus, TrashBin } from "@gravity-ui/icons";
import { toast } from "sonner";
import { api, extractErrorMessage, type Collection } from "@/api/client";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { PosterCard } from "@/components/media/PosterCard";
import {
  Button,
  Dialog,
  EmptyState,
  FilterPill,
  FormField,
  HoldToConfirmButton,
  Input,
  PageHeader,
  PosterGridSkeleton,
  Select,
  Skeleton,
  Surface,
} from "@/components/ui/primitives";

type CollectionKind = "custom" | "smart" | "watchlist";

const COLLECTION_KIND_OPTIONS = [
  { value: "custom", label: "Custom Collection" },
  { value: "watchlist", label: "Watchlist" },
  { value: "smart", label: "Smart Collection (Rating 7.5+)" },
] as const;

function CreateCollectionDialog({
  onClose,
  onCreated,
}: {
  onClose: () => void;
  onCreated: (created: Collection) => void;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const [kind, setKind] = useState<CollectionKind>("custom");
  const [description, setDescription] = useState("");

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
      onCreated(created);
      onClose();
      void queryClient.invalidateQueries({ queryKey: ["collections"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title="New Collection"
      description="Organize movies and series into custom shelves or smart rule collections."
    >
      <div className="space-y-3">
        <FormField label="Name" htmlFor="col-name">
          <Input
            id="col-name"
            data-testid="collection-name-input"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="4K Sci-Fi Classics"
          />
        </FormField>
        <FormField label="Kind" htmlFor="col-kind">
          <Select
            id="col-kind"
            value={kind}
            onValueChange={setKind}
            options={COLLECTION_KIND_OPTIONS}
            fullWidth
          />
        </FormField>
        <FormField label="Description (optional)" htmlFor="col-desc">
          <Input
            id="col-desc"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="Curated HDR favorites"
          />
        </FormField>
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="accent"
            size="sm"
            data-testid="collection-save-btn"
            disabled={!name.trim() || createCollection.isPending}
            onClick={() => createCollection.mutate()}
          >
            Create
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

export function WatchlistPage() {
  const openMedia = useOpenMedia();
  const queryClient = useQueryClient();
  const { launchMedia } = usePlaybackLauncher();

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);

  const { data: collections = [], isLoading } = useQuery({
    queryKey: ["collections"],
    queryFn: async () => {
      const { data } = await api.GET("/collections");
      return data?.items ?? [];
    },
  });

  const activeCol =
    collections.find((c) => c.id === selectedId) ?? collections[0] ?? null;

  const { data: detail, isFetching: isFetchingDetail } = useQuery({
    queryKey: ["collections", activeCol?.id],
    queryFn: async () => {
      if (!activeCol) return null;
      const { data } = await api.GET("/collections/{collectionId}", {
        params: { path: { collectionId: activeCol.id } },
      });
      return data ?? null;
    },
    enabled: !!activeCol?.id,
    placeholderData: keepPreviousData,
  });
  const loadingDetail = !detail && isFetchingDetail;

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

  return (
    <div className="p-6 sm:p-10 space-y-6">
      <PageHeader
        icon={Bookmark}
        title="Watchlist & Collections"
        subtitle="Personal watchlists, curated collections, and smart rule-based shelves"
        actions={
          <Button
            variant="accent"
            size="sm"
            data-testid="new-collection-btn"
            onClick={() => setCreateOpen(true)}
          >
            <Plus className="w-4 h-4" /> New Collection
          </Button>
        }
      />

      {/* Collection Tabs */}
      <div className="flex items-center gap-2 overflow-x-auto no-scrollbar h-9">
        {isLoading
          ? (["col-sk-1", "col-sk-2", "col-sk-3"] as const).map((key) => (
              <div
                key={key}
                className="h-7 w-28 rounded-full shrink-0 aether-skeleton"
              />
            ))
          : collections.map((col) => (
              <FilterPill
                key={col.id}
                active={activeCol?.id === col.id}
                onClick={() => setSelectedId(col.id)}
                className="px-4"
              >
                {col.name}
                <span className="font-mono tabular-nums text-[10px] opacity-60 ml-1">
                  {col.itemCount}
                </span>
              </FilterPill>
            ))}
      </div>

      {isLoading ? (
        <Skeleton shape="card" />
      ) : !activeCol ? (
        <EmptyState
          message="No collections created yet."
          action={
            <Button
              variant="glass"
              size="sm"
              onClick={() => setCreateOpen(true)}
            >
              Create your first collection
            </Button>
          }
        />
      ) : (
        <div className="space-y-4">
          <Surface
            variant="card"
            radius="2xl"
            padding="none"
            className="p-4 flex items-center justify-between gap-4"
          >
            <div className="min-w-0 flex-1">
              <div className="text-sm font-semibold truncate">
                {activeCol.name}
              </div>
              <div className="font-mono tabular-nums text-[10px] text-ink-subtle uppercase truncate">
                {activeCol.kind} · {detail?.items.length ?? activeCol.itemCount}{" "}
                items
                {activeCol.description ? ` · ${activeCol.description}` : ""}
              </div>
            </div>
            <HoldToConfirmButton
              disabled={deleteCollection.isPending}
              onConfirm={() => deleteCollection.mutate(activeCol.id)}
              hint="Hold to delete collection"
            >
              <TrashBin className="w-3.5 h-3.5" /> Hold to Delete
            </HoldToConfirmButton>
          </Surface>

          {loadingDetail ? (
            <PosterGridSkeleton count={6} />
          ) : (detail?.items ?? []).length === 0 ? (
            <EmptyState
              className="p-10"
              message="This collection is empty. Bookmark titles from Home or Media Details to add them here."
            />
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

      {createOpen && (
        <CreateCollectionDialog
          onClose={() => setCreateOpen(false)}
          onCreated={(created) => setSelectedId(created.id)}
        />
      )}
    </div>
  );
}
