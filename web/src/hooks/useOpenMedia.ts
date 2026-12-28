import { useCallback } from "react";
import { useNavigate } from "@tanstack/react-router";
import type { MediaItem } from "@/api/client";

export function useOpenMedia() {
  const navigate = useNavigate();

  return useCallback(
    (item: MediaItem) => {
      void navigate({
        to: item.kind === "series" ? "/series/$mediaId" : "/movie/$mediaId",
        params: { mediaId: item.id },
      });
    },
    [navigate],
  );
}
