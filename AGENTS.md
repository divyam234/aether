# AGENTS.md — AETHER Design System & Engineering Rules

Authoritative rules for all contributions to **AETHER** (`/home/bhunter/repos/github/aether`).

## 1. Architecture & Strict Tech Stack
- **Backend**: Go modular monolith (`bin/aether`) with `pgx/v5`, `sqlc` (`gen/db`), `goose` (`db/migrations`), TypeSpec (`spec/`) → `gen/openapi/openapi.yaml` → `ogen` (`gen/oas`, `/api/v1/*`), `riverpro`, `go-vidthumb` (CGO + FFmpeg), raw `net/http` `/stream/*` (Range, HLS, WebVTT, SSE).
- **Single-binary SPA**: `web/embed.go` embeds `web/dist/` via `//go:embed all:dist` served from `internal/server/server.go`.
- **Frontend (`web/`)**:
  - **Runtime & tooling**: **Bun 1.5** (`bun check --no-script`, `bun lint --no-script src e2e`, `bun fmt --no-script src e2e`) + **Vite 6** (`worker.format: "es"` for `jassub`). Do **NOT** use `tsc`, ESLint, Prettier, or Vitest.
  - **UI & styling**: **Tailwind CSS v4** + **`@base-ui/react`** + **`tailwind-variants`** (NO shadcn), **`@gravity-ui/icons`** (NO `lucide-react`), `@fontsource-variable/inter` + `@fontsource-variable/jetbrains-mono`.
  - **State & data**: `@tanstack/react-router` (file-based `web/src/routes/` via `@tanstack/router-plugin` with `autoCodeSplitting: true`), `@tanstack/react-query` + `openapi-react-query` (`$api`), `@tanstack/react-store` (NO Zustand), `@tanstack/react-virtual`, `openapi-fetch` strictly typed against `web/src/api/schema.d.ts` (zero mock data).
  - **Player**: Video.js 10 (`@videojs/react` + `@videojs/hlsjs-video`) + dynamic `jassub`.
  - **Task runner**: Always use `justfile` (`just --list`). Never reintroduce `Taskfile.yml`.

## 2. OKLCH & Semantic Token Rule (Zero Hardcoded Colors)
- Every color token lives in `web/src/styles/tokens.css` as **`oklch(...)`** or **`color-mix(in oklch, ...)`** inside `@theme` / `:root`.
- **Never** write hardcoded `#hex`, `rgb()`, `rgba()`, or raw Tailwind color palettes (`bg-black`, `text-white`, `border-white`, `emerald-*`, `rose-*`, `amber-*`, `sky-*`, `zinc-*`, `slate-*`, `gray-*`, `neutral-*`, `red-*`, `green-*`, `blue-*`, `yellow-*`) inside `web/src/`.
- Always use semantic tokens: `bg-canvas`, `bg-surface`, `bg-surface-elevated`, `bg-surface-hover`, `bg-surface-active`, `text-ink`, `text-ink-secondary`, `text-ink-muted`, `text-ink-subtle`, `text-ink-faint`, `bg-accent`, `text-on-accent`, `border-line`, `border-line-strong`, `border-line-hover`, `success*`, `warning*`, `danger*`, `info*`, and `shadow-*`.
- Profile default accent colors use `oklch(1 0 0)` (migration `0001_init.sql`, `internal/auth/auth.go`, `web/src/styles/color.ts`). Dynamic runtime media colors pass through `toSafeCssColor()` and CSS custom properties.

## 3. Base UI First + `tailwind-variants` + `cn` Rule
- **Always use `@base-ui/react/*` primitives instead of raw native HTML interactive/form elements.**
  - Outside `web/src/components/ui/`, **never** render raw `<button>`, `<input>`, `<select>`, `<textarea>`, `<form>`, or `<label>`.
  - Use our wrappers exported from `web/src/components/ui/primitives.tsx`: `Button`, `BaseButton`, `FilterPill`, `Input`, `Textarea`, `Form`, `FormField`, `Select`, `Switch`, `Slider`, `ProgressBar`, `Divider`, `ProfileAvatar`, `Dialog`, `Sheet`, `TooltipProvider`, `Tooltip`, `SegmentedTabs`, `HoldToConfirmButton`, `Surface`, `Badge`, `StatusPill`, `Skeleton`, `PosterGridSkeleton`, `EmptyState`, `PageHeader`.
- **Always style & extend primitives with `tailwind-variants` (`tv`) and `cn` (`clsx` + `twMerge`).**
  - Define reusable single- and multi-slot `tv()` recipes in `web/src/components/ui/variants.ts`.
  - Import `cn`, `clsx`, `twMerge`, `tv`, and `type VariantProps` from `web/src/lib/cn.ts` (backed by `tailwind-variants`).
  - Compose class overrides exclusively with `cn(recipe(...), className)` so conflicting Tailwind utilities merge cleanly.

## 4. Motion & Design Engineering Rules
- **Frequency gate**: 100+/day keyboard shortcuts (like `⌘K` `CommandPalette`) **never** animate.
- **Explicit properties only**: Never use `transition-all` or slow `duration-500` UI transitions. Use `--ease-silky`, `--ease-in-out`, and `--ease-drawer` from `tokens.css`.
- **No `animate-pulse`**: Use `.aether-skeleton` and `.aether-live-dot`.
- **Pointer gating & reduced motion**: All hover transforms/glows live inside `@media (hover: hover) and (pointer: fine)`. Every motion rule ships with specificity-matched `@media (prefers-reduced-motion: reduce)` fallbacks.
- **Tactile feedback**: Pressable elements use `.aether-press` / `.aether-press-subtle`. Destructive actions use `HoldToConfirmButton` (timer-driven, never `transitionend`).
- **Silky Rail contract**: Desktop rail expands `68px → 232px` on `cubic-bezier(0.22, 1, 0.36, 1)` with Pin toggle and `data-testid="silky-rail"`.

## 5. React & State Patterns
- Mutate store state strictly via typed actions exported from `web/src/state/store.ts` (never scatter direct `appStore.setState` calls).
- Use typed pub-sub (`emitWatchPartyEvent` / `subscribeWatchParty`) instead of `window.dispatchEvent(new CustomEvent(...))`.
- Use TanStack `useQuery` for async reads and polling (including `/auth/me` and TV device polling); avoid manual `useEffect` fetch/interval loops.
- Consolidate multi-modal state into discriminated unions and render mount-fresh dialog subcomponents so forms reset naturally on close.
- Avoid accent/glow prop-drilling — drive theming from CSS custom properties on `:root`.
- Use `useId()` for SVG gradient/clip IDs, `useDebouncedValue()` for search inputs, and never nest interactive controls (use stretched `<Link>` / `BaseButton` + sibling `z-20` action button inside `<article>` / `<Surface>`).
- **File-based routing + `loader` preloading + `useSuspenseQuery`**:
  - Define routes in `web/src/routes/` (`__root.tsx`, `index.tsx`, `movie.$mediaId.tsx`, etc.) with `loader: ({ context: { queryClient } }) => queryClient.ensureQueryData($api.queryOptions(...))`.
  - Read preloaded data with `$api.useSuspenseQuery(...)` and avoid page-level loading skeletons on preloaded routes.
  - Always use TanStack Router `<Link>` (not `<BaseButton onClick={navigate}>`) for sidebar nav items, poster cards, and shelf links so `defaultPreload: "intent"` preloads chunks and API data on hover.

## 6. Catalog-First Data & Postgres Rules
- **`catalog_items` is the single source of truth** for discovery, Home hero/shelves, Search (`⌘K`), detail pages, Cast & Crew filmography, Seasons & Episodes, and `vchordrq` 768-D "More Like This" / "For You" recommendations.
- **Zero stub rows in `media_items`**: Never materialize or insert into `media_items` on click (`POST /catalog/materialize` is removed). `media_items` is strictly for local files scanned from disk (`ListMediaItems` requires an active `media_files` row). Never reintroduce Stage 3 River enrichment workflows (`fetch_artwork`, `finalize_media`, etc.).
- **Direct catalog IDs**: Pass `tmdb:movie:<id>` / `tmdb:series:<id>` directly to `/api/v1/media/{mediaId}`, `/streams`, `/similar`, `/segments`, `/subtitles`, and `/playback-info` (resolved read-only via `getMediaItemOrCatalog` in `internal/api/catalog_ref.go`).
- **Multi-signal catalog search**: `catalog_items.search_vector` is auto-computed on snapshot import via `GENERATED ALWAYS AS (catalog_search_vector(...)) STORED` (weighted across title, original title, directors, cast, studios, genres, release year, tagline, overview) + `pg_trgm` typo tolerance + direct IMDb/TMDB ID lookup.
- **PgDog transaction-pooling safety**: Never use session-level `pg_advisory_lock` — always use transaction-scoped `pg_advisory_xact_lock` inside a transaction (`internal/db/db.go`).

## 7. Verification Gates (Must All Pass)
```bash
just web-fmt
just web-check
# Zero hardcoded colors or raw Tailwind palettes:
rg "#[0-9a-fA-F]{3,8}|rgba?\(|(bg|text|border|ring|from|via|to)-(black|white|emerald|rose|amber|sky|zinc|slate|gray|neutral|red|green|blue|yellow)" web/src --glob '!schema.d.ts'
# Zero forbidden motion classes:
rg "transition-all|duration-500|animate-pulse" web/src
# Zero raw native HTML interactive/form elements outside ui/:
rg "<(button|input|select|textarea|form|label)\b" web/src --glob '!web/src/components/ui/**'
just build
just test-go
just test-e2e
```
