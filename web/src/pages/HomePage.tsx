import { Link } from "@tanstack/react-router";
import {
  Bookmark,
  BookmarkFill,
  ChevronRight,
  FolderPlus,
  PlayFill,
  Sparkles,
} from "@gravity-ui/icons";
import { $api } from "@/api/client";
import { useMaterializeCatalog } from "@/hooks/useMaterializeCatalog";
import { useOpenMedia } from "@/hooks/useOpenMedia";
import { usePlaybackLauncher } from "@/hooks/usePlaybackLauncher";
import { useWatchlist } from "@/hooks/useWatchlist";
import { DiscoveryPosterCard } from "@/components/media/DiscoveryPosterCard";
import { MediaArt } from "@/components/media/MediaArt";
import {
  Badge,
  BaseButton,
  Button,
  ButtonLink,
  ProgressBar,
  Surface,
} from "@/components/ui/primitives";
import { surfaceVariants } from "@/components/ui/variants";

export function HomePage() {
  const openMedia = useOpenMedia();
  const { openCatalogItem, materializingId } = useMaterializeCatalog();
  const { launchMedia } = usePlaybackLauncher();
  const { watchlistIds, toggleWatchlist } = useWatchlist();

  const { data: home } = $api.useSuspenseQuery("get", "/home");
  const { data: exploreData } = $api.useSuspenseQuery(
    "get",
    "/discover/explore",
  );

  const hero = home.hero;
  const continueWatching = home.continueWatching ?? [];
  const nextUp = home.nextUp ?? [];

  const catalogShelves = (exploreData.shelves ?? []).filter(
    (s) => s.items.length > 0,
  );

  const catalogHero =
    catalogShelves[0]?.items.find((i) => i.backdropUrl || i.posterUrl) ??
    catalogShelves[0]?.items[0] ??
    null;

  const isEmpty =
    !catalogHero &&
    !hero &&
    continueWatching.length === 0 &&
    nextUp.length === 0 &&
    catalogShelves.length === 0;

  if (isEmpty) {
    return (
      <div className="min-h-[75svh] flex items-center justify-center p-6 md:p-10">
        <Surface
          variant="card"
          radius="3xl"
          padding="none"
          className="aether-enter max-w-lg w-full p-8 text-center space-y-5"
        >
          <div className="w-12 h-12 mx-auto rounded-2xl bg-accent text-on-accent flex items-center justify-center">
            <Sparkles className="w-6 h-6" />
          </div>
          <div className="space-y-1.5">
            <h1 className="text-xl font-bold">Your AETHER Library is Ready</h1>
            <p className="text-xs text-ink-muted leading-relaxed">
              Add a local media folder under Library Management or install a
              Stremio-compatible manifest add-on under Sources to start
              streaming.
            </p>
          </div>
          <div className="flex flex-wrap items-center justify-center gap-3">
            <ButtonLink to="/sources" variant="accent">
              <FolderPlus className="w-4 h-4" /> Add Media Library
            </ButtonLink>
            <ButtonLink to="/discover" variant="glass">
              Explore Discover
            </ButtonLink>
            <ButtonLink to="/sources" variant="glass">
              Configure Add-ons
            </ButtonLink>
          </div>
        </Surface>
      </div>
    );
  }

  return (
    <div className="pb-20">
      {/* FULL-BLEED CINEMATIC HERO (always powered by TMDB catalog shelves) */}
      {(catalogHero || hero) && (
        <section className="relative h-[380px] sm:h-[460px] lg:h-[520px] w-full overflow-hidden">
          <MediaArt
            src={
              catalogHero
                ? catalogHero.backdropUrl || catalogHero.posterUrl
                : hero?.backdropUrl || hero?.posterUrl
            }
            alt={catalogHero ? catalogHero.title : (hero?.title ?? "")}
            accentColor={catalogHero ? undefined : hero?.accentColor}
            aspect="backdrop"
            className="w-full h-full"
          />
          <div className="absolute inset-0 bg-gradient-to-r from-canvas via-canvas/65 to-transparent" />
          <div className="absolute inset-0 bg-gradient-to-t from-canvas via-canvas/25 to-transparent" />

          <div className="absolute inset-0 flex flex-col justify-end p-6 sm:p-10 lg:p-12 max-w-2xl">
            <div className="flex items-center flex-wrap gap-2 mb-3">
              <Badge
                tone="glass"
                shape="pill"
                mono
                className="uppercase tracking-wider"
              >
                Trending ·{" "}
                {(catalogHero ? catalogHero.kind : hero?.kind) === "movie"
                  ? "Movie"
                  : "Series"}
              </Badge>
              {!catalogHero && hero?.contentRating && (
                <Badge tone="canvas" shape="pill" mono>
                  {hero.contentRating}
                </Badge>
              )}
              {typeof (catalogHero ? catalogHero.rating : hero?.rating) ===
                "number" &&
                (catalogHero
                  ? (catalogHero.rating ?? 0)
                  : (hero?.rating ?? 0)) > 0 && (
                  <span className="font-mono tabular-nums text-xs text-ink-secondary">
                    ★{" "}
                    {(catalogHero
                      ? (catalogHero.rating ?? 0)
                      : (hero?.rating ?? 0)
                    ).toFixed(1)}
                  </span>
                )}
              {(catalogHero ? catalogHero.releaseYear : hero?.releaseYear) && (
                <span className="font-mono tabular-nums text-xs text-ink-muted">
                  {catalogHero ? catalogHero.releaseYear : hero?.releaseYear}
                </span>
              )}
            </div>

            <h1 className="text-3xl sm:text-5xl font-bold tracking-tight leading-[1.06] mb-3">
              {catalogHero ? catalogHero.title : hero?.title}
            </h1>
            {(catalogHero ? catalogHero.overview : hero?.overview) && (
              <p className="text-xs sm:text-sm text-ink-secondary line-clamp-2 max-w-xl mb-6 leading-relaxed">
                {catalogHero ? catalogHero.overview : hero?.overview}
              </p>
            )}

            <div className="flex flex-wrap items-center gap-3">
              <Button
                variant="accent"
                size="lg"
                disabled={
                  catalogHero ? materializingId === catalogHero.id : false
                }
                onClick={() => {
                  if (catalogHero) {
                    void openCatalogItem(catalogHero);
                  } else if (hero) {
                    void launchMedia(hero);
                  }
                }}
              >
                <PlayFill className="w-4 h-4" /> Play Now
              </Button>
              <Button
                variant="glass"
                size="lg"
                disabled={
                  catalogHero ? materializingId === catalogHero.id : false
                }
                onClick={() => {
                  if (catalogHero) {
                    void openCatalogItem(catalogHero);
                  } else if (hero) {
                    openMedia(hero);
                  }
                }}
              >
                Details &amp; Streams
              </Button>
              {!catalogHero && hero && (
                <Button
                  variant="glass"
                  size="icon"
                  aria-label={
                    watchlistIds.has(hero.id)
                      ? "Remove from Watchlist"
                      : "Add to Watchlist"
                  }
                  onClick={() => toggleWatchlist.mutate(hero.id)}
                >
                  {watchlistIds.has(hero.id) ? (
                    <BookmarkFill className="w-4 h-4 text-accent" />
                  ) : (
                    <Bookmark className="w-4 h-4" />
                  )}
                </Button>
              )}
            </div>
          </div>
        </section>
      )}

      <div className="px-6 sm:px-10 lg:px-12 space-y-10 mt-6">
        {/* CONTINUE WATCHING */}
        {continueWatching.length > 0 && (
          <section className="space-y-4">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold tracking-tight">
                Continue Watching
              </h2>
              <Link
                to="/library"
                className="group text-xs text-ink-subtle hover:text-ink flex items-center gap-1 transition-colors duration-150 aether-press cursor-pointer"
              >
                View All{" "}
                <ChevronRight className="w-3.5 h-3.5 aether-nudge-right" />
              </Link>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
              {continueWatching.slice(0, 6).map((cw) => {
                const pct =
                  cw.progress.durationSeconds > 0
                    ? Math.min(
                        100,
                        Math.round(
                          (cw.progress.positionSeconds /
                            cw.progress.durationSeconds) *
                            100,
                        ),
                      )
                    : 0;
                const remainingMin = Math.max(
                  1,
                  Math.round(
                    (cw.progress.durationSeconds -
                      cw.progress.positionSeconds) /
                      60,
                  ),
                );
                return (
                  <BaseButton
                    key={`${cw.media.id}-${cw.episode?.id ?? "movie"}`}
                    type="button"
                    onClick={() =>
                      void launchMedia(cw.media, {
                        episode: cw.episode,
                        startPositionSeconds: cw.progress.positionSeconds,
                      })
                    }
                    className={surfaceVariants({
                      variant: "card",
                      radius: "2xl",
                      padding: "none",
                      interactive: true,
                      className:
                        "group relative text-left overflow-hidden focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus cursor-pointer",
                    })}
                  >
                    <div className="relative aspect-[16/9] overflow-hidden">
                      <MediaArt
                        src={
                          cw.episode?.stillUrl ||
                          cw.media.backdropUrl ||
                          cw.media.posterUrl
                        }
                        alt={cw.media.title}
                        accentColor={cw.media.accentColor}
                        aspect="backdrop"
                        className="aether-media-zoom w-full h-full"
                      />
                      <div className="absolute inset-0 bg-gradient-to-t from-canvas via-canvas/30 to-transparent" />
                      <div className="aether-play-overlay absolute inset-0 flex items-center justify-center">
                        <div className="aether-play-badge w-11 h-11 rounded-full bg-ink text-canvas flex items-center justify-center shadow-elevated">
                          <PlayFill className="w-4 h-4 ml-0.5" />
                        </div>
                      </div>
                      <div className="absolute bottom-3 left-3.5 right-3.5 flex items-end justify-between gap-2">
                        <div className="min-w-0">
                          <div className="text-xs font-semibold truncate">
                            {cw.media.title}
                          </div>
                          <div className="font-mono tabular-nums text-[10px] text-ink-muted truncate">
                            {cw.episode
                              ? `S${String(cw.episode.seasonNumber).padStart(2, "0")}E${String(cw.episode.episodeNumber).padStart(2, "0")} · ${cw.episode.title}`
                              : `${remainingMin}m remaining`}
                          </div>
                        </div>
                        <span className="font-mono tabular-nums text-[10px] text-ink-secondary shrink-0">
                          {pct}%
                        </span>
                      </div>
                    </div>
                    <ProgressBar
                      value={pct}
                      size="sm"
                      ariaLabel={`${cw.media.title} progress`}
                    />
                  </BaseButton>
                );
              })}
            </div>
          </section>
        )}

        {/* NEXT UP */}
        {nextUp.length > 0 && (
          <section className="space-y-4">
            <h2 className="text-sm font-semibold tracking-tight">Next Up</h2>
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
              {nextUp.slice(0, 8).map((n) => (
                <BaseButton
                  key={n.episode.id}
                  type="button"
                  onClick={() =>
                    void launchMedia(n.media, { episode: n.episode })
                  }
                  className={surfaceVariants({
                    variant: "card",
                    radius: "2xl",
                    padding: "none",
                    interactive: true,
                    className:
                      "group text-left overflow-hidden focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus cursor-pointer",
                  })}
                >
                  <div className="relative aspect-[16/9] overflow-hidden">
                    <MediaArt
                      src={n.episode.stillUrl || n.media.backdropUrl}
                      alt={n.episode.title}
                      accentColor={n.media.accentColor}
                      aspect="still"
                      className="aether-media-zoom w-full h-full"
                    />
                    <div className="absolute inset-0 bg-gradient-to-t from-canvas/80 via-transparent to-transparent" />
                    <Badge
                      tone="canvas"
                      shape="tag"
                      mono
                      className="absolute top-2 left-2"
                    >
                      S{String(n.episode.seasonNumber).padStart(2, "0")}E
                      {String(n.episode.episodeNumber).padStart(2, "0")}
                    </Badge>
                  </div>
                  <div className="p-3">
                    <div className="text-xs font-semibold truncate">
                      {n.media.title}
                    </div>
                    <div className="text-[11px] text-ink-muted truncate">
                      {n.episode.title}
                    </div>
                  </div>
                </BaseButton>
              ))}
            </div>
          </section>
        )}

        {/* CATALOG SHELVES (Trending, Popular, Now Playing, For You) */}
        {catalogShelves.slice(0, 6).map((shelf) => (
          <section key={shelf.id} className="space-y-4">
            <div className="flex items-center justify-between gap-2">
              <div className="space-y-0.5">
                <h2 className="text-sm font-semibold tracking-tight">
                  {shelf.title}
                </h2>
                {shelf.subtitle && (
                  <p className="text-[11px] text-ink-subtle">
                    {shelf.subtitle}
                  </p>
                )}
              </div>
              <Link
                to="/shelf/$shelfId"
                params={{ shelfId: shelf.id }}
                className="group text-xs text-ink-subtle hover:text-ink flex items-center gap-1 transition-colors duration-150 aether-press cursor-pointer"
              >
                Explore More{" "}
                <ChevronRight className="w-3.5 h-3.5 aether-nudge-right" />
              </Link>
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
              {shelf.items.slice(0, 12).map((item) => (
                <DiscoveryPosterCard
                  key={item.id}
                  item={item}
                  busy={materializingId === item.id}
                  onOpen={(di) => void openCatalogItem(di)}
                />
              ))}
            </div>
          </section>
        ))}
      </div>
    </div>
  );
}
