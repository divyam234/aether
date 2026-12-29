import { useCallback } from "react";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";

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

  const openCatalogItem = useCallback(
    async (item: MaterializableItem) => {
      if (item.localMediaId) {
        void navigate({
          to: item.kind === "series" ? "/series/$mediaId" : "/movie/$mediaId",
          params: { mediaId: item.localMediaId },
        });
        return;
      }

      if (item.externalIds.tmdb) {
        void navigate({
          to: item.kind === "series" ? "/series/$mediaId" : "/movie/$mediaId",
          params: { mediaId: `tmdb:${item.kind}:${item.externalIds.tmdb}` },
        });
        return;
      }

      toast.error(`Missing TMDB ID for "${item.title}"`);
    },
    [navigate],
  );

  return { openCatalogItem, materializingId: null as string | null };
}
