import { useCallback, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { api, extractErrorMessage } from "@/api/client";

export interface MaterializableItem {
  id: string;
  kind: "movie" | "series";
  title: string;
  overview?: string;
  releaseYear?: number;
  rating?: number;
  genres?: string[];
  posterUrl?: string;
  backdropUrl?: string;
  externalIds: {
    imdb?: string;
    tmdb?: string;
    tvdb?: string;
    anilist?: string;
  };
  sourceAddonId?: string;
  localMediaId?: string;
}

export function useMaterializeCatalog() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const lockRef = useRef(false);
  const [materializingId, setMaterializingId] = useState<string | null>(null);

  const openCatalogItem = useCallback(
    async (item: MaterializableItem) => {
      if (item.localMediaId) {
        void navigate({
          to: item.kind === "series" ? "/series/$mediaId" : "/movie/$mediaId",
          params: { mediaId: item.localMediaId },
        });
        return;
      }

      if (lockRef.current) return;
      lockRef.current = true;
      setMaterializingId(item.id);
      try {
        const externalId =
          item.externalIds.imdb ||
          (item.externalIds.tmdb
            ? `tmdb:${item.externalIds.tmdb}`
            : item.externalIds.anilist
              ? `anilist:${item.externalIds.anilist}`
              : item.id);
        const { data, error } = await api.POST("/catalog/materialize", {
          body: {
            kind: item.kind,
            externalId,
            externalIds: item.externalIds,
            addonId: item.sourceAddonId,
            title: item.title,
            overview: item.overview,
            releaseYear: item.releaseYear,
            rating: item.rating,
            genres: item.genres,
            posterUrl: item.posterUrl,
            backdropUrl: item.backdropUrl,
          },
        });
        if (error || !data) {
          toast.error(
            extractErrorMessage(error, "Failed to open catalog title"),
          );
          return;
        }
        void queryClient.invalidateQueries({ queryKey: ["media"] });
        void queryClient.invalidateQueries({ queryKey: ["discover"] });
        void queryClient.invalidateQueries({ queryKey: ["discover-explore"] });
        void queryClient.invalidateQueries({ queryKey: ["release-calendar"] });
        void queryClient.invalidateQueries({ queryKey: ["catalog-browse"] });
        void navigate({
          to: data.kind === "series" ? "/series/$mediaId" : "/movie/$mediaId",
          params: { mediaId: data.id },
        });
      } catch (err) {
        toast.error(extractErrorMessage(err, "Failed to open catalog title"));
      } finally {
        lockRef.current = false;
        setMaterializingId(null);
      }
    },
    [navigate, queryClient],
  );

  return { openCatalogItem, materializingId };
}
