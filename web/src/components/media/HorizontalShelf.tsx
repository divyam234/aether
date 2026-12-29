import { useCallback, useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { ChevronLeft, ChevronRight } from "@gravity-ui/icons";
import { cn } from "@/lib/cn";
import { BaseButton } from "@/components/ui/primitives";

interface HorizontalShelfProps {
  title: string;
  subtitle?: string;
  shelfId?: string;
  to?: "/library" | "/discover";
  children: React.ReactNode;
  className?: string;
}

export function HorizontalShelf({
  title,
  subtitle,
  shelfId,
  to,
  children,
  className,
}: HorizontalShelfProps) {
  const railRef = useRef<HTMLDivElement>(null);
  const rafRef = useRef<number | null>(null);
  const [canPrev, setCanPrev] = useState(false);
  const [canNext, setCanNext] = useState(true);

  const updateArrows = useCallback(() => {
    const el = railRef.current;
    if (!el) return;
    const nextPrev = el.scrollLeft > 4;
    const nextNext = el.scrollLeft + el.clientWidth < el.scrollWidth - 4;
    setCanPrev((p) => (p === nextPrev ? p : nextPrev));
    setCanNext((n) => (n === nextNext ? n : nextNext));
  }, []);

  const handleScroll = useCallback(() => {
    if (rafRef.current !== null) return;
    rafRef.current = requestAnimationFrame(() => {
      rafRef.current = null;
      updateArrows();
    });
  }, [updateArrows]);

  useEffect(() => {
    updateArrows();
    const el = railRef.current;
    if (!el) return;
    const ro = new ResizeObserver(updateArrows);
    ro.observe(el);
    return () => {
      ro.disconnect();
      if (rafRef.current !== null) cancelAnimationFrame(rafRef.current);
    };
  }, [updateArrows]);

  const scrollByPage = (dir: -1 | 1) => {
    const el = railRef.current;
    if (!el) return;
    const step = Math.max(el.clientWidth * 0.82, 320);
    el.scrollBy({ left: dir * step, behavior: "smooth" });
  };

  return (
    <section
      className={cn("space-y-3", className)}
      style={{ contentVisibility: "auto", containIntrinsicSize: "300px" }}
    >
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          {shelfId ? (
            <Link
              to="/shelf/$shelfId"
              params={{ shelfId }}
              className="group inline-flex items-center gap-1.5 text-base sm:text-lg font-bold tracking-tight text-ink hover:text-ink/85 transition-colors duration-150"
            >
              <span className="truncate">{title}</span>
              <ChevronRight className="w-4 h-4 text-ink-subtle group-hover:text-ink aether-nudge-right shrink-0" />
            </Link>
          ) : to ? (
            <Link
              to={to}
              className="group inline-flex items-center gap-1.5 text-base sm:text-lg font-bold tracking-tight text-ink hover:text-ink/85 transition-colors duration-150"
            >
              <span className="truncate">{title}</span>
              <ChevronRight className="w-4 h-4 text-ink-subtle group-hover:text-ink aether-nudge-right shrink-0" />
            </Link>
          ) : (
            <h2 className="text-base sm:text-lg font-bold tracking-tight text-ink truncate">
              {title}
            </h2>
          )}
          {subtitle && (
            <p className="text-xs text-ink-subtle truncate mt-0.5">
              {subtitle}
            </p>
          )}
        </div>

        <div className="hidden sm:flex items-center gap-1.5 shrink-0">
          <BaseButton
            type="button"
            disabled={!canPrev}
            aria-label={`Scroll ${title} left`}
            onClick={() => scrollByPage(-1)}
            className={cn(
              "w-8 h-8 rounded-full border border-line bg-surface flex items-center justify-center transition-[background-color,border-color,opacity,transform] duration-150 ease-[var(--ease-silky)] aether-press",
              canPrev
                ? "text-ink hover:bg-surface-hover hover:border-line-hover cursor-pointer"
                : "text-ink-faint opacity-35 cursor-default",
            )}
          >
            <ChevronLeft className="w-4 h-4" />
          </BaseButton>
          <BaseButton
            type="button"
            disabled={!canNext}
            aria-label={`Scroll ${title} right`}
            onClick={() => scrollByPage(1)}
            className={cn(
              "w-8 h-8 rounded-full border border-line bg-surface flex items-center justify-center transition-[background-color,border-color,opacity,transform] duration-150 ease-[var(--ease-silky)] aether-press",
              canNext
                ? "text-ink hover:bg-surface-hover hover:border-line-hover cursor-pointer"
                : "text-ink-faint opacity-35 cursor-default",
            )}
          >
            <ChevronRight className="w-4 h-4" />
          </BaseButton>
        </div>
      </div>

      <div
        ref={railRef}
        onScroll={handleScroll}
        className="flex gap-3.5 overflow-x-auto no-scrollbar pt-1.5 -mt-1.5 pb-1"
        style={{ contain: "layout style" }}
      >
        {children}
      </div>
    </section>
  );
}
