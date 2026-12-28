import { useState } from "react";
import { useStore } from "@tanstack/react-store";
import { PlayFill } from "@gravity-ui/icons";
import type { MediaItem } from "@/api/client";
import { appStore } from "@/state/store";
import { MediaArt } from "./MediaArt";

interface PosterCardProps {
  item: MediaItem;
  onOpen: (item: MediaItem) => void;
  onPlay?: (item: MediaItem) => void;
}

export function PosterCard({ item, onOpen, onPlay }: PosterCardProps) {
  const [hover, setHover] = useState(false);
  const glowIntensity = useStore(appStore, (s) => s.glowIntensity);
  const isTV = useStore(appStore, (s) => s.tvMode);

  const accentHex = /^#[0-9A-Fa-f]{6}$/.test(item.accentColor)
    ? item.accentColor
    : "#38BDF8";
  const glowAlpha = Math.round((glowIntensity / 100) * 115)
    .toString(16)
    .padStart(2, "0");

  return (
    <div
      role="button"
      tabIndex={0}
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
      onClick={() => onOpen(item)}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onOpen(item);
        }
      }}
      className={`group text-left space-y-2 focus:outline-none cursor-pointer transition-all duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] ${
        isTV ? "focus:scale-105" : ""
      }`}
    >
      <div
        style={{
          boxShadow:
            hover && glowIntensity > 0
              ? `0 20px 44px -12px ${accentHex}${glowAlpha}`
              : "none",
        }}
        className={`relative aspect-[2/3] rounded-2xl overflow-hidden bg-[#09090B] border transition-all duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] ${
          isTV
            ? "border-white/[0.1] group-hover:border-white group-focus:border-white group-hover:ring-2 group-hover:ring-white group-focus:ring-2 group-focus:ring-white"
            : "border-white/[0.08] group-hover:border-white/[0.24] group-hover:-translate-y-0.5"
        }`}
      >
        <MediaArt
          src={item.posterUrl}
          alt={item.title}
          accentColor={accentHex}
          aspect="poster"
          className="w-full h-full"
        />
        {typeof item.rating === "number" && item.rating > 0 && (
          <span className="absolute top-2.5 right-2.5 px-2 py-0.5 rounded-full bg-black/80 backdrop-blur-md border border-white/[0.12] font-mono text-[10px] font-semibold text-white">
            ★ {item.rating.toFixed(1)}
          </span>
        )}
        <span className="absolute bottom-2.5 left-2.5 px-2 py-0.5 rounded-md bg-black/80 backdrop-blur-md border border-white/[0.1] font-mono text-[9px] uppercase text-white/80">
          {item.contentRating || item.kind}
        </span>
        {onPlay && (
          <div className="absolute inset-0 bg-black/35 opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center">
            <button
              type="button"
              aria-label={`Play ${item.title}`}
              onClick={(e) => {
                e.stopPropagation();
                onPlay(item);
              }}
              className="w-11 h-11 rounded-full bg-white text-black flex items-center justify-center shadow-2xl scale-90 group-hover:scale-100 transition-transform duration-300 cursor-pointer"
            >
              <PlayFill className="w-4 h-4 ml-0.5" />
            </button>
          </div>
        )}
      </div>
      <div className="px-0.5">
        <div
          className={`${isTV ? "text-sm" : "text-xs"} font-semibold truncate text-white/95`}
        >
          {item.title}
        </div>
        <div className="font-mono text-[10px] text-white/45">
          {item.releaseYear ?? "—"} ·{" "}
          {item.kind === "movie" ? "Movie" : "Series"}
        </div>
      </div>
    </div>
  );
}
