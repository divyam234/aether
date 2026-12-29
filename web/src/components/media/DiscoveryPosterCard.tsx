import { Link } from "@tanstack/react-router";
import { useStore } from "@tanstack/react-store";
import type { DiscoveryItem } from "@/api/client";
import { cn } from "@/lib/cn";
import { appStore } from "@/state/store";
import { Badge } from "@/components/ui/primitives";
import { mediaCardVariants } from "@/components/ui/variants";
import { MediaArt } from "./MediaArt";

interface DiscoveryPosterCardProps {
  item: DiscoveryItem;
  onOpen: (item: DiscoveryItem) => void;
  busy?: boolean;
}

export function DiscoveryPosterCard({
  item,
  busy = false,
}: DiscoveryPosterCardProps) {
  const isTV = useStore(appStore, (s) => s.tvMode);
  const styles = mediaCardVariants({ tvMode: isTV });
  const targetMediaId =
    item.localMediaId ??
    (item.externalIds.tmdb
      ? `tmdb:${item.kind}:${item.externalIds.tmdb}`
      : item.id);

  return (
    <article className={cn(styles.root(), busy && "opacity-70")}>
      <div className="relative">
        <div className={styles.frame()}>
          <MediaArt
            src={item.posterUrl}
            alt={item.title}
            aspect="poster"
            className="w-full h-full"
          />
          {typeof item.rating === "number" && item.rating > 0 && (
            <Badge
              tone="canvas"
              shape="pill"
              mono
              className="absolute top-2.5 right-2.5 px-2 font-semibold text-ink pointer-events-none"
            >
              ★ {item.rating.toFixed(1)}
            </Badge>
          )}
          {item.hasLocalFile ? (
            <Badge
              tone="success"
              shape="tag"
              mono
              className="absolute bottom-2.5 left-2.5 text-[9px] uppercase pointer-events-none"
            >
              On Server
            </Badge>
          ) : item.localMediaId ? (
            <Badge
              tone="info"
              shape="tag"
              mono
              className="absolute bottom-2.5 left-2.5 text-[9px] uppercase pointer-events-none"
            >
              In Catalog
            </Badge>
          ) : (
            <Badge
              tone="canvas"
              shape="tag"
              mono
              className="absolute bottom-2.5 left-2.5 text-[9px] uppercase pointer-events-none max-w-[85%] truncate"
            >
              {item.sourceName}
            </Badge>
          )}
        </div>
      </div>

      <div className="px-0.5 space-y-0.5">
        <div
          className={cn(
            "font-semibold truncate text-ink",
            isTV ? "text-sm" : "text-xs",
          )}
        >
          {item.title}
        </div>
        <div className="font-mono tabular-nums text-[10px] text-ink-subtle">
          {item.releaseYear ?? "—"} ·{" "}
          {item.kind === "movie" ? "Movie" : "Series"}
        </div>
        {item.reason && (
          <div className="text-[10px] text-accent truncate">{item.reason}</div>
        )}
      </div>

      <Link
        to={item.kind === "series" ? "/series/$mediaId" : "/movie/$mediaId"}
        params={{ mediaId: targetMediaId }}
        aria-label={item.title}
        className="absolute inset-0 z-10 rounded-2xl focus:outline-none focus-visible:ring-2 focus-visible:ring-focus focus-visible:ring-offset-2 focus-visible:ring-offset-canvas cursor-pointer"
      />
    </article>
  );
}
