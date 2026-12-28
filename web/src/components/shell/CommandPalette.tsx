import { useEffect, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useStore } from "@tanstack/react-store";
import { Command } from "cmdk";
import { Magnifier } from "@gravity-ui/icons";
import { api, type MediaItem } from "@/api/client";
import { appStore, setCmdOpen } from "@/state/store";
import { MediaArt } from "@/components/media/MediaArt";

const QUICK_SCREENS = [
  { to: "/", label: "Home" },
  { to: "/library", label: "Library" },
  { to: "/search", label: "Advanced Search" },
  { to: "/sources", label: "Sources" },
  { to: "/server", label: "Server" },
  { to: "/settings", label: "Settings" },
];

export function CommandPalette() {
  const open = useStore(appStore, (s) => s.cmdOpen);
  const [query, setQuery] = useState("");
  const navigate = useNavigate();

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

  const { data } = useQuery({
    queryKey: ["cmdk-search", query],
    queryFn: async () => {
      if (query.trim().length > 0) {
        const { data: res } = await api.GET("/search", {
          params: { query: { q: query.trim(), limit: 8 } },
        });
        return res?.items ?? [];
      }
      const { data: list } = await api.GET("/media", {
        params: { query: { limit: 6, sort: "rating" } },
      });
      return list?.items ?? [];
    },
    enabled: open,
    staleTime: 10_000,
  });

  if (!open) return null;

  const items: MediaItem[] = data ?? [];

  const handleOpenItem = (item: MediaItem) => {
    setCmdOpen(false);
    setQuery("");
    void navigate({
      to: item.kind === "movie" ? "/movie/$mediaId" : "/series/$mediaId",
      params: { mediaId: item.id },
    });
  };

  return (
    <div
      data-testid="command-palette"
      className="fixed inset-0 z-50 flex items-start justify-center pt-[10vh] px-4 bg-black/85 backdrop-blur-md"
      onClick={() => setCmdOpen(false)}
    >
      <Command
        shouldFilter={false}
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-xl rounded-3xl bg-[#09090B] border border-white/[0.15] shadow-2xl overflow-hidden"
      >
        <div className="p-4 border-b border-white/[0.09] flex items-center gap-3">
          <Magnifier className="w-4 h-4 text-white/50 shrink-0" />
          <Command.Input
            autoFocus
            value={query}
            onValueChange={setQuery}
            placeholder="Search movies, series, anime, or jump to any screen..."
            className="bg-transparent text-sm text-white placeholder:text-white/35 focus:outline-none flex-1"
          />
          <button
            type="button"
            onClick={() => setCmdOpen(false)}
            className="px-2 py-0.5 rounded-md bg-white/[0.08] font-mono text-[10px] text-white/60 cursor-pointer"
          >
            ESC
          </button>
        </div>

        <Command.List className="p-3 max-h-[60vh] overflow-y-auto space-y-4">
          <div className="flex flex-wrap gap-1.5 px-1">
            {QUICK_SCREENS.map((sc) => (
              <button
                key={sc.to}
                type="button"
                onClick={() => {
                  void navigate({ to: sc.to });
                  setCmdOpen(false);
                }}
                className="px-3 py-1 rounded-full bg-black border border-white/[0.1] hover:border-white/35 text-xs text-white/75 cursor-pointer"
              >
                {sc.label}
              </button>
            ))}
          </div>

          <Command.Group className="space-y-1">
            {items.length === 0 ? (
              <div className="py-8 text-center text-xs text-white/45">
                {query.trim()
                  ? `No matches for "${query}"`
                  : "No indexed media yet."}
              </div>
            ) : (
              items.map((item) => (
                <Command.Item
                  key={item.id}
                  value={item.id}
                  onSelect={() => handleOpenItem(item)}
                  className="w-full p-2.5 rounded-2xl hover:bg-white/[0.06] data-[selected=true]:bg-white/[0.08] flex items-center justify-between gap-3 text-left transition-colors cursor-pointer"
                >
                  <div className="flex items-center gap-3 min-w-0">
                    <div className="w-10 h-14 rounded-lg overflow-hidden shrink-0 border border-white/[0.08]">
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
                      <div className="font-mono text-[10px] text-white/45">
                        {item.releaseYear ?? "—"} · {item.kind}
                      </div>
                    </div>
                  </div>
                  {typeof item.rating === "number" && item.rating > 0 && (
                    <span className="font-mono text-xs text-amber-300 shrink-0">
                      ★ {item.rating.toFixed(1)}
                    </span>
                  )}
                </Command.Item>
              ))
            )}
          </Command.Group>
        </Command.List>
      </Command>
    </div>
  );
}
