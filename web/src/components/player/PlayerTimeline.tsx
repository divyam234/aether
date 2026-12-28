import { Slider as BaseSlider } from "@base-ui/react/slider";
import type { MediaSegment } from "@/api/client";
import { cn } from "@/lib/cn";
import { sliderVariants } from "@/components/ui/variants";
import { formatClock } from "./PlayerStatsOverlay";

export function PlayerTimeline({
  currentTime,
  duration,
  segments,
  onSeek,
}: {
  currentTime: number;
  duration: number;
  segments: MediaSegment[];
  onSeek: (nextSeconds: number) => void;
}) {
  const styles = sliderVariants({ variant: "timeline" });
  const maxDuration = duration > 0 ? duration : 100;
  const clampedValue = Math.min(maxDuration, Math.max(0, currentTime));

  return (
    <div className="flex items-center gap-3">
      <span className="font-mono tabular-nums text-[11px] text-ink-secondary w-16">
        {formatClock(currentTime)}
      </span>
      <BaseSlider.Root
        min={0}
        max={maxDuration}
        step={0.5}
        value={clampedValue}
        onValueChange={(next) => {
          const val = typeof next === "number" ? next : (next[0] ?? 0);
          onSeek(val);
        }}
        aria-label="Seek timeline"
        className={cn(styles.root(), "flex-1")}
      >
        <BaseSlider.Control className={styles.control()}>
          <BaseSlider.Track className={styles.track()}>
            {duration > 0 &&
              segments
                .filter((seg) => seg.kind === "intro" || seg.kind === "credits")
                .map((seg) => {
                  const leftPct = Math.min(
                    100,
                    Math.max(0, (seg.startSeconds / duration) * 100),
                  );
                  const widthPct = Math.min(
                    100 - leftPct,
                    Math.max(
                      0.5,
                      ((seg.endSeconds - seg.startSeconds) / duration) * 100,
                    ),
                  );
                  return (
                    <span
                      key={`span-${seg.id}`}
                      style={{
                        left: `${leftPct}%`,
                        width: `${widthPct}%`,
                      }}
                      className={cn(
                        "absolute inset-y-0 pointer-events-none",
                        seg.kind === "intro"
                          ? "bg-info-solid/35"
                          : "bg-warning-solid/35",
                      )}
                    />
                  );
                })}
            <BaseSlider.Indicator className={styles.indicator()} />
            {duration > 0 &&
              segments.map((seg) => (
                <span
                  key={seg.id}
                  style={{
                    left: `${Math.min(100, (seg.startSeconds / duration) * 100)}%`,
                  }}
                  title={seg.title || seg.kind}
                  className="absolute top-1/2 -translate-y-1/2 w-1 h-2.5 bg-ink/60 rounded-full pointer-events-none"
                />
              ))}
          </BaseSlider.Track>
          <BaseSlider.Thumb className={styles.thumb()} />
        </BaseSlider.Control>
      </BaseSlider.Root>
      <span className="font-mono tabular-nums text-[11px] text-ink-muted w-16 text-right">
        {formatClock(duration)}
      </span>
    </div>
  );
}
