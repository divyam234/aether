import { useEffect, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Command } from "cmdk";
import { MagicWand, Magnifier } from "@gravity-ui/icons";
import { api, type MediaItem } from "@/api/client";
import { appStore, setCmdOpen } from "@/state/store";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { MediaArt } from "@/components/media/MediaArt";
import { Badge, Button } from "@/components/ui/primitives";
import { surfaceVariants } from "@/components/ui/variants";

const QUICK_SCREENS = [
  { to: "/", label: "Home" },
  { to: "/discover", label: "Discover" },
  { to: "/library", label: "Library" },
  { to: "/calendar", label: "Calendar" },
  { to: "/search", label: "Search" },
  { to: "/sources", label: "Add-ons & Sources" },
  { to: "/settings", label: "Settings" },
] as const;

function CommandPaletteDialog() {
  const [query, setQuery] = useState("");
  const debouncedQuery = useDebouncedValue(query.trim(), 180);
  const navigate = useNavigate();
  const openMedia = useOpenMedia();
  const { openCatalogItem } = useMaterializeCatalog();

  const { data } = useQuery({
    queryKey: ["cmdk-search", debouncedQuery],
    queryFn: async () => {
      if (debouncedQuery.length > 0) {
        const { data: res } = await api.GET("/search", {
          params: { query: { q: debouncedQuery, limit: 8 } },
        });
        return res?.items ?? [];
      }
      const { data: list } = await api.GET("/media", {
        params: { query: { limit: 6, sort: "rating" } },
      });
      return list?.items ?? [];
    },
    enabled: false,
    staleTime: 10_000,
    placeholderData: (prev) => prev,
  });

  const { data: catalogData } = useQuery({
    queryKey: ["cmdk-catalog", debouncedQuery],
    queryFn: async () => {
      const { data: res } = await api.GET("/catalog/browse", {
        params: { query: { search: debouncedQuery } },
      });
      return res?.items ?? [];
    },
    enabled: debouncedQuery.length >= 2,
    staleTime: 15_000,
  });

  const items: MediaItem[] = data ?? [];
  const localIds = new Set(items.map((item) => item.id));
  const remoteItems = (catalogData ?? [])
    .filter((ci) => !ci.localMediaId || !localIds.has(ci.localMediaId))
    .slice(0, 5);

  const handleOpenItem = (item: MediaItem) => {
    setCmdOpen(false);
    openMedia(item);
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Command palette"
      data-testid="command-palette"
      className="fixed inset-0 z-50 flex items-start justify-center pt-[10svh] px-4 bg-scrim backdrop-blur-md"
      onClick={() => setCmdOpen(false)}
    >
      <Command
        shouldFilter={false}
        onClick={(e) => e.stopPropagation()}
        className={surfaceVariants({
          variant: "card",
          radius: "3xl",
          padding: "none",
          className:
            "w-full max-w-xl border-line-strong shadow-modal overflow-hidden",
        })}
      >
        <div className="p-4 border-b border-line flex items-center gap-3">
          <Magnifier className="w-4 h-4 text-ink-muted shrink-0" />
          <Command.Input
            autoFocus
            value={query}
            onValueChange={setQuery}
            placeholder="Search movies, series, anime, or jump to any screen..."
            className="bg-transparent text-sm text-ink placeholder:text-ink-faint focus:outline-none flex-1"
          />
          <Button
            variant="subtle"
            size="none"
            onClick={() => setCmdOpen(false)}
            className="px-2 py-0.5 rounded-md font-mono text-[10px]"
          >
            ESC
          </Button>
        </div>

        <Command.List className="p-3 max-h-[60svh] overflow-y-auto space-y-4">
          <div className="flex flex-wrap gap-1.5 px-1">
            {QUICK_SCREENS.map((sc) => (
              <Button
                key={sc.to}
                variant="pill"
                size="xs"
                onClick={() => {
                  void navigate({ to: sc.to });
                  setCmdOpen(false);
                }}
                className="bg-canvas font-normal"
              >
                {sc.label}
              </Button>
            ))}
          </div>

          <Command.Group className="space-y-1">
            {debouncedQuery.length >= 2 && (
              <Command.Item
                value={`vibe:${debouncedQuery}`}
                data-testid="cmdk-vibe-jump"
                onSelect={() => {
                  setCmdOpen(false);
                  void navigate({
                    to: "/search",
                    search: { mode: "vibe", q: debouncedQuery },
                  });
                }}
                className="w-full p-2.5 rounded-2xl border border-transparent hover:bg-surface-hover data-[selected=true]:bg-surface-active data-[selected=true]:border-line-strong flex items-center justify-between gap-3 text-left transition-[background-color,border-color] duration-120 ease-[var(--ease-silky)] cursor-pointer"
              >
                <div className="flex items-center gap-3 min-w-0">
                  <div className="w-9 h-9 rounded-xl bg-accent/15 text-accent flex items-center justify-center shrink-0">
                    <MagicWand className="w-4 h-4" />
                  </div>
                  <div className="min-w-0">
                    <div className="text-xs font-semibold truncate">
                      Search by Vibe AI: &ldquo;{debouncedQuery}&rdquo;
                    </div>
                    <div className="text-[11px] text-ink-subtle truncate">
                      Natural-language semantic match via local embeddings
                    </div>
                  </div>
                </div>
                <Badge tone="accent" shape="tag" mono className="shrink-0">
                  Vibe
                </Badge>
              </Command.Item>
            )}

            {items.length === 0 && remoteItems.length === 0 ? (
              <div className="py-8 text-center text-xs text-ink-subtle">
                {debouncedQuery
                  ? `No matches for "${debouncedQuery}"`
                  : "Type to search movies, series, actors, directors, or IMDb IDs..."}
              </div>
            ) : (
              <>
                {remoteItems.map((ci) => (
                  <Command.Item
                    key={`cat:${ci.id}`}
                    value={`cat:${ci.id}`}
                    onSelect={() => {
                      setCmdOpen(false);
                      void openCatalogItem(ci);
                    }}
                    className="w-full p-2.5 rounded-2xl border border-transparent hover:bg-surface-hover data-[selected=true]:bg-surface-active data-[selected=true]:border-line-strong flex items-center justify-between gap-3 text-left transition-[background-color,border-color] duration-120 ease-[var(--ease-silky)] cursor-pointer"
                  >
                    <div className="flex items-center gap-3 min-w-0">
                      <div className="w-10 h-14 rounded-lg overflow-hidden shrink-0 border border-line">
                        <MediaArt
                          src={ci.posterUrl}
                          alt={ci.title}
                          aspect="poster"
                          className="w-full h-full"
                        />
                      </div>
                      <div className="min-w-0">
                        <div className="text-sm font-semibold truncate">
                          {ci.title}
                        </div>
                        <div className="font-mono tabular-nums text-[10px] text-ink-subtle">
                          {ci.releaseYear ?? "—"} · {ci.kind}
                        </div>
                      </div>
                    </div>
                    <Badge
                      tone="canvas"
                      shape="tag"
                      mono
                      className="shrink-0 max-w-[120px] truncate"
                    >
                      {ci.sourceAddonName}
                    </Badge>
                  </Command.Item>
                ))}

                {items.map((item) => (
                  <Command.Item
                    key={item.id}
                    value={item.id}
                    onSelect={() => handleOpenItem(item)}
                    className="w-full p-2.5 rounded-2xl border border-transparent hover:bg-surface-hover data-[selected=true]:bg-surface-active data-[selected=true]:border-line-strong flex items-center justify-between gap-3 text-left transition-[background-color,border-color] duration-120 ease-[var(--ease-silky)] cursor-pointer"
                  >
                    <div className="flex items-center gap-3 min-w-0">
                      <div className="w-10 h-14 rounded-lg overflow-hidden shrink-0 border border-line">
                        <MediaArt
                          src={item.posterUrl}
                          alt={item.title}
                          accentColor={item.accentColor}
                          aspect="poster"
                          className="w-full h-full"
                        />
                      </div>
                      <div className="min-w-0">
                        <div className="text-sm font-semibold truncate">
                          {item.title}
                        </div>
                        <div className="font-mono tabular-nums text-[10px] text-ink-subtle">
                          {item.releaseYear ?? "—"} · {item.kind}
                        </div>
                      </div>
                    </div>
                    {typeof item.rating === "number" && item.rating > 0 && (
                      <span className="font-mono tabular-nums text-xs text-warning shrink-0">
                        ★ {item.rating.toFixed(1)}
                      </span>
                    )}
                  </Command.Item>
                ))}
              </>
            )}
          </Command.Group>
        </Command.List>

        <div className="px-4 py-2 border-t border-line-subtle bg-canvas/40 flex items-center justify-between font-mono text-[10px] text-ink-faint">
          <span>↑↓ Navigate · ↵ Open · ESC Close</span>
          <span>AETHER</span>
        </div>
      </Command>
    </div>
  );
}

export function CommandPalette() {
  const open = useStore(appStore, (s) => s.cmdOpen);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setCmdOpen(!appStore.state.cmdOpen);
      } else if (e.key === "Escape" && appStore.state.cmdOpen) {
        setCmdOpen(false);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // 100+/day keyboard shortcut: intentionally zero open/close animation;
  // unmounting clears query state cleanly with no reset effect.
  if (!open) return null;
  return <CommandPaletteDialog />;
}
