import { useState } from "react";
import { withStreamAuth } from "@/api/client";

interface MediaArtProps {
  src?: string | null;
  alt: string;
  accentColor?: string;
  aspect?: "poster" | "16:9" | "backdrop" | "still";
  className?: string;
}

export function MediaArt({
  src,
  alt,
  accentColor = "#38BDF8",
  aspect = "16:9",
  className = "",
}: MediaArtProps) {
  const [errored, setErrored] = useState(false);
  const isWide =
    aspect === "16:9" || aspect === "backdrop" || aspect === "still";
  const resolved = src ? withStreamAuth(src) : "";
  const accent = /^#[0-9A-Fa-f]{6}$/.test(accentColor)
    ? accentColor
    : "#38BDF8";

  if (resolved && !errored) {
    return (
      <div
        className={`relative overflow-hidden select-none bg-black ${className}`}
      >
        <img
          src={resolved}
          alt={alt}
          loading="lazy"
          onError={() => setErrored(true)}
          className="w-full h-full object-cover"
        />
      </div>
    );
  }

  return (
    <div
      className={`relative overflow-hidden select-none bg-black ${className}`}
      style={{
        background: `radial-gradient(circle at ${isWide ? "72% 32%" : "50% 26%"}, ${accent}62 0%, ${accent}22 44%, #000000 88%)`,
      }}
    >
      <svg
        viewBox={isWide ? "0 0 640 360" : "0 0 320 480"}
        className="w-full h-full opacity-35"
        preserveAspectRatio="xMidYMid slice"
        aria-hidden="true"
      >
        <defs>
          <linearGradient
            id={`grad-${accent.slice(1)}`}
            x1="0%"
            y1="0%"
            x2="100%"
            y2="100%"
          >
            <stop offset="0%" stopColor={accent} stopOpacity="0.45" />
            <stop offset="100%" stopColor="#000000" stopOpacity="0" />
          </linearGradient>
        </defs>
        <circle
          cx={isWide ? 460 : 160}
          cy={isWide ? 120 : 150}
          r={isWide ? 180 : 120}
          fill={`url(#grad-${accent.slice(1)})`}
        />
        <path
          d={
            isWide
              ? "M0 290 Q 220 210 640 270 L 640 360 L 0 360 Z"
              : "M0 360 Q 160 280 320 340 L 320 480 L 0 480 Z"
          }
          fill="#000000"
          fillOpacity="0.55"
        />
      </svg>
    </div>
  );
}
