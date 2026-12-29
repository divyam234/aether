import type { CSSProperties } from "react";
import { Link } from "@tanstack/react-router";
import { useStore } from "@tanstack/react-store";
import { PlayFill } from "@gravity-ui/icons";
import type { MediaItem } from "@/api/client";
import { cn } from "@/lib/cn";
import { appStore } from "@/state/store";
import { toSafeCssColor } from "@/styles/color";
import { Badge, BaseButton } from "@/components/ui/primitives";
import { mediaCardVariants } from "@/components/ui/variants";
import { MediaArt } from "./MediaArt";

interface PosterCardProps {
  item: MediaItem;
  onOpen: (item: MediaItem) => void;
  onPlay?: (item: MediaItem) => void;
}

export function PosterCard({ item, onPlay }: PosterCardProps) {
  const isTV = useStore(appStore, (s) => s.tvMode);
  const accentColor = toSafeCssColor(item.accentColor);
  const glowStyle = { "--poster-accent": accentColor } as CSSProperties;
  const styles = mediaCardVariants({ tvMode: isTV });
  const targetMediaId = item.externalIds?.tmdb
    ? `tmdb:${item.kind}:${item.externalIds.tmdb}`
    : item.id;

  return (
    <article className={styles.root()}>
      <div className="relative">
        <div aria-hidden="true" style={glowStyle} className={styles.glow()} />
        <div className={styles.frame()}>
          <MediaArt
            src={item.posterUrl}
            alt={item.title}
            accentColor={accentColor}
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
          <Badge
            tone="canvas"
            shape="tag"
            mono
            className="absolute bottom-2.5 left-2.5 text-[9px] uppercase pointer-events-none"
          >
            {item.contentRating || item.kind}
          </Badge>
          {onPlay && (
            <div className={styles.playOverlay()}>
              <BaseButton
                type="button"
                aria-label={`Play ${item.title}`}
                onClick={() => onPlay(item)}
                className={styles.playBadge()}
              >
                <PlayFill className="w-4 h-4 ml-0.5" />
              </BaseButton>
            </div>
          )}
        </div>
      </div>

      <div className="px-0.5">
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
