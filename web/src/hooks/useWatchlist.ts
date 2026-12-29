import { useMemo } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";

export function useWatchlist() {
  const queryClient = useQueryClient();

  const { data: collections = [] } = useQuery({
    queryKey: ["collections"],
    queryFn: async () => {
      const { data } = await api.GET("/collections");
      return data?.items ?? [];
    },
  });

  const watchlistCol = collections.find((c) => c.kind === "watchlist");

  const { data: watchlistDetail } = useQuery({
    queryKey: ["collections", watchlistCol?.id],
    queryFn: async () => {
      if (!watchlistCol) return null;
      const { data } = await api.GET("/collections/{collectionId}", {
        params: { path: { collectionId: watchlistCol.id } },
      });
      return data ?? null;
    },
    enabled: !!watchlistCol?.id,
  });

  const watchlistIds: ReadonlySet<string> = useMemo(() => {
    const ids = new Set<string>();
    for (const item of watchlistDetail?.items ?? []) {
      ids.add(item.id);
      if (item.externalIds?.tmdb) {
        ids.add(`tmdb:${item.kind}:${item.externalIds.tmdb}`);
      }
    }
    return ids;
  }, [watchlistDetail?.items]);

  const toggleWatchlist = useMutation({
    mutationFn: async (mediaItemId: string) => {
      let targetId = watchlistCol?.id;
      if (!targetId) {
        const created = await api.POST("/collections", {
          body: { name: "Watchlist", kind: "watchlist" },
        });
        if (created.error || !created.data) {
          throw new Error(
            extractErrorMessage(created.error, "Could not create Watchlist"),
          );
        }
        targetId = created.data.id;
      }
      if (watchlistIds.has(mediaItemId)) {
        const { error } = await api.DELETE(
          "/collections/{collectionId}/items/{mediaItemId}",
          {
            params: { path: { collectionId: targetId, mediaItemId } },
          },
        );
        if (error) throw new Error(extractErrorMessage(error));
        return false;
      }
      const { error } = await api.POST("/collections/{collectionId}/items", {
        body: { mediaItemId },
        params: { path: { collectionId: targetId } },
      });
      if (error) throw new Error(extractErrorMessage(error));
      return true;
    },
    onSuccess: (added) => {
      toast.success(added ? "Added to Watchlist" : "Removed from Watchlist");
      void queryClient.invalidateQueries({ queryKey: ["collections"] });
    },
    onError: (err) => toast.error(extractErrorMessage(err)),
  });

  return { watchlistIds, toggleWatchlist };
}
