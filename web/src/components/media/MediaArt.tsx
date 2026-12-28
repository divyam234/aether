import { type CSSProperties, useCallback, useId, useState } from "react";
import { withStreamAuth } from "@/api/client";
import { cn } from "@/lib/cn";
import { toSafeCssColor } from "@/styles/color";

interface MediaArtProps {
  src?: string | null;
  alt: string;
  accentColor?: string;
  aspect?: "poster" | "16:9" | "backdrop" | "still";
  className?: string;
}

function MediaArtImage({
  src,
  alt,
  isWide,
}: {
  src: string;
  alt: string;
  isWide: boolean;
}) {
  const [status, setStatus] = useState<"loading" | "loaded" | "error">(
    "loading",
  );

  const imgRef = useCallback((el: HTMLImageElement | null) => {
    if (el && el.complete && el.naturalWidth > 0) {
      setStatus("loaded");
    }
  }, []);

  if (status === "error") return null;

  return (
    <img
      ref={imgRef}
      src={src}
      alt={alt}
      width={isWide ? 1280 : 600}
      height={isWide ? 720 : 900}
      loading="lazy"
      onLoad={() => setStatus("loaded")}
      onError={() => setStatus("error")}
      className={`absolute inset-0 w-full h-full object-cover transition-opacity duration-200 ease-[var(--ease-silky)] ${
        status === "loaded" ? "opacity-100" : "opacity-0"
      }`}
    />
  );
}

export function MediaArt({
  src,
  alt,
  accentColor,
  aspect = "16:9",
  className = "",
}: MediaArtProps) {
  const gradId = useId();
  const isWide =
    aspect === "16:9" || aspect === "backdrop" || aspect === "still";
  const resolved = src ? withStreamAuth(src) : "";
  const accent = toSafeCssColor(accentColor);

  const artStyle = {
    "--art-accent": accent,
    "--art-x": isWide ? "72%" : "50%",
    "--art-y": isWide ? "32%" : "26%",
  } as CSSProperties;

  return (
    <div
      className={cn(
        "aether-media-art-bg relative overflow-hidden select-none bg-canvas",
        className,
      )}
      style={artStyle}
    >
      <svg
        viewBox={isWide ? "0 0 640 360" : "0 0 320 480"}
        width={isWide ? 640 : 320}
        height={isWide ? 360 : 480}
        className="w-full h-full opacity-35"
        preserveAspectRatio="xMidYMid slice"
        aria-hidden="true"
      >
        <defs>
          <linearGradient id={gradId} x1="0%" y1="0%" x2="100%" y2="100%">
            <stop offset="0%" stopColor={accent} stopOpacity="0.45" />
            <stop
              offset="100%"
              stopColor="var(--color-canvas)"
              stopOpacity="0"
            />
          </linearGradient>
        </defs>
        <circle
          cx={isWide ? 460 : 160}
          cy={isWide ? 120 : 150}
          r={isWide ? 180 : 120}
          fill={`url(#${gradId})`}
        />
        <path
          d={
            isWide
              ? "M0 290 Q 220 210 640 270 L 640 360 L 0 360 Z"
              : "M0 360 Q 160 280 320 340 L 320 480 L 0 480 Z"
          }
          fill="var(--color-canvas)"
          fillOpacity="0.55"
        />
      </svg>
      {resolved && (
        <MediaArtImage
          key={resolved}
          src={resolved}
          alt={alt}
          isWide={isWide}
        />
      )}
    </div>
  );
}
