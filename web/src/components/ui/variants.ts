import { tv } from "@/lib/cn";

export const buttonVariants = tv({
  base: "inline-flex items-center justify-center gap-2 font-semibold transition-[transform,background-color,border-color,color,box-shadow,opacity,filter] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer disabled:opacity-45 disabled:pointer-events-none select-none focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus focus-visible:ring-offset-2 focus-visible:ring-offset-canvas",
  variants: {
    variant: {
      accent:
        "rounded-full bg-accent text-on-accent font-bold aether-accent-btn shadow-accent-glow",
      glass:
        "rounded-full bg-surface-elevated/85 backdrop-blur-xl border border-line-strong hover:border-line-hover text-ink shadow-specular",
      surface:
        "rounded-xl bg-canvas border border-line-strong hover:border-line-hover text-ink-secondary hover:text-ink",
      ghost: "rounded-xl text-ink-muted hover:text-ink hover:bg-surface-hover",
      danger:
        "rounded-xl bg-danger-soft border border-danger-border text-danger hover:bg-danger-hover",
      pill: "rounded-full bg-surface border border-line hover:border-line-hover text-ink-secondary hover:text-ink",
      subtle:
        "rounded-lg bg-surface-hover hover:bg-surface-active text-ink-muted hover:text-ink",
      iconGlass:
        "rounded-full bg-surface-elevated/85 backdrop-blur-2xl border border-line-strong hover:border-line-hover text-ink",
      iconGhost:
        "rounded-full hover:bg-surface-active text-ink-secondary hover:text-ink",
      iconSubtle:
        "rounded-xl bg-surface-hover hover:bg-surface-active text-ink",
      navLink:
        "rounded-xl text-ink-muted hover:text-ink hover:bg-surface-hover font-medium",
      cardAction:
        "rounded-2xl bg-surface border border-line hover:border-line-hover hover:bg-surface-subtle text-left aether-press-subtle",
    },
    size: {
      xs: "px-3 py-1 text-[11px]",
      sm: "px-4 py-2 text-xs",
      md: "px-5 py-2.5 text-xs",
      lg: "px-7 py-3 text-xs",
      icon: "p-2 rounded-full",
      iconSm: "p-1.5 rounded-lg",
      iconLg: "p-2.5 rounded-full",
      none: "p-0",
    },
    fullWidth: {
      true: "w-full",
    },
  },
  defaultVariants: {
    variant: "surface",
    size: "md",
  },
});

export const filterPillVariants = tv({
  base: "inline-flex items-center justify-center shrink-0 whitespace-nowrap rounded-full font-semibold border transition-[background-color,border-color,color,transform] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
  variants: {
    active: {
      true: "bg-accent text-on-accent border-transparent",
      false: "bg-surface border-line text-ink-muted hover:text-ink",
    },
    size: {
      sm: "px-3 py-1 text-xs",
      md: "px-3.5 py-1.5 text-xs",
    },
  },
  defaultVariants: {
    active: false,
    size: "md",
  },
});

export const navItemVariants = tv({
  base: "inline-flex items-center transition-[background-color,border-color,color,transform,box-shadow] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
  variants: {
    surface: {
      rail: "w-full gap-3.5 px-2.5 py-2 rounded-xl text-xs whitespace-nowrap",
      dock: "relative p-2.5 rounded-full",
      sheet: "p-3 rounded-2xl border gap-2 text-xs font-medium",
    },
    active: {
      true: "bg-accent text-on-accent font-semibold",
      false: "text-ink-muted hover:text-ink",
    },
    tvMode: {
      true: "",
    },
  },
  compoundVariants: [
    {
      surface: "rail",
      active: true,
      class: "shadow-accent-glow",
    },
    {
      surface: "rail",
      active: false,
      class: "font-medium hover:bg-surface-hover",
    },
    {
      surface: "rail",
      tvMode: true,
      class: "py-2.5",
    },
    {
      surface: "sheet",
      active: true,
      class: "border-transparent",
    },
    {
      surface: "sheet",
      active: false,
      class: "bg-canvas border-line text-ink-secondary hover:border-line-hover",
    },
  ],
  defaultVariants: {
    surface: "rail",
    active: false,
  },
});

export const surfaceVariants = tv({
  base: "border transition-[border-color,background-color,box-shadow] duration-200 ease-[var(--ease-silky)]",
  variants: {
    variant: {
      card: "bg-surface border-line shadow-specular",
      elevated:
        "bg-surface-elevated/85 backdrop-blur-2xl border-line-strong shadow-elevated",
      inset: "bg-canvas border-line-subtle",
      glass:
        "bg-surface-elevated/80 backdrop-blur-2xl border-line-strong border-t-line-hover shadow-elevated",
      info: "bg-info-soft border-info-border text-info",
    },
    radius: {
      xl: "rounded-xl",
      "2xl": "rounded-2xl",
      "3xl": "rounded-3xl",
    },
    padding: {
      none: "",
      sm: "p-3.5",
      md: "p-5",
      lg: "p-6",
    },
    interactive: {
      true: "hover:border-line-hover hover:bg-surface-subtle aether-press-subtle",
    },
  },
  defaultVariants: {
    variant: "card",
    radius: "2xl",
    padding: "md",
  },
});

export const badgeVariants = tv({
  base: "inline-flex items-center gap-1 border",
  variants: {
    tone: {
      neutral: "bg-surface-hover border-line text-ink-secondary",
      glass: "bg-surface-active backdrop-blur-md border-line-strong text-ink",
      canvas: "bg-canvas/85 border-line text-ink-secondary",
      accent: "bg-accent border-transparent text-on-accent font-semibold",
      success: "bg-success-soft border-success-border text-success",
      warning: "bg-warning-soft border-warning-border text-warning",
      danger: "bg-danger-soft border-danger-border text-danger",
      info: "bg-info-soft border-info-border text-info",
    },
    shape: {
      pill: "px-2.5 py-0.5 rounded-full text-[10px]",
      tag: "px-2 py-0.5 rounded-md text-[10px]",
    },
    mono: {
      true: "font-mono tabular-nums",
    },
  },
  defaultVariants: {
    tone: "neutral",
    shape: "pill",
    mono: false,
  },
});

export const statusPillVariants = tv({
  slots: {
    root: "inline-flex items-center border font-mono tabular-nums text-[10px] transition-[background-color,border-color,color,transform] duration-150 ease-[var(--ease-silky)]",
    dot: "w-2 h-2 rounded-full shrink-0",
  },
  variants: {
    status: {
      online: {
        root: "bg-success-soft border-success-border text-success",
        dot: "bg-success aether-live-dot",
      },
      warning: {
        root: "bg-warning-soft border-warning-border text-warning",
        dot: "bg-warning-solid",
      },
      info: {
        root: "bg-info-soft border-info-border text-info",
        dot: "bg-info aether-live-dot",
      },
    },
    fullWidth: {
      true: {
        root: "w-full gap-3 px-2.5 py-2 rounded-xl whitespace-nowrap",
        dot: "ml-1",
      },
      false: {
        root: "gap-2 px-3 py-1 rounded-full text-[11px]",
      },
    },
  },
  defaultVariants: {
    status: "online",
    fullWidth: false,
  },
});

export const inputVariants = tv({
  base: "w-full bg-canvas border border-line-strong focus:border-line-focus focus-visible:ring-2 focus-visible:ring-ink/20 rounded-xl text-xs text-ink placeholder:text-ink-faint focus:outline-none transition-[border-color,box-shadow,background-color] duration-150 ease-[var(--ease-silky)] disabled:opacity-45",
  variants: {
    mono: {
      true: "font-mono",
    },
    size: {
      sm: "px-2.5 py-1.5",
      md: "px-3.5 py-2",
    },
  },
  defaultVariants: {
    size: "md",
  },
});

export const fieldVariants = tv({
  slots: {
    root: "space-y-1.5",
    label: "block text-[11px] font-medium text-ink-muted",
    description: "text-[11px] text-ink-subtle",
    error: "text-[11px] text-danger",
  },
});

export const selectVariants = tv({
  slots: {
    trigger:
      "inline-flex items-center justify-between gap-2 bg-canvas border border-line-strong hover:border-line-hover focus-visible:border-line-focus focus-visible:ring-2 focus-visible:ring-ink/20 rounded-xl px-3.5 py-2 text-xs text-ink focus:outline-none transition-[border-color,box-shadow,background-color,transform] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer data-[popup-open]:border-line-focus min-w-[140px]",
    value: "truncate text-left",
    icon: "w-3.5 h-3.5 text-ink-subtle shrink-0 transition-transform duration-150 ease-[var(--ease-silky)]",
    popup:
      "aether-popover z-[60] min-w-[var(--anchor-width)] max-h-72 overflow-y-auto p-1.5 rounded-2xl bg-surface/95 backdrop-blur-2xl border border-line-strong shadow-popover focus:outline-none",
    list: "space-y-0.5",
    item: "relative flex items-center justify-between gap-3 px-2.5 py-1.5 rounded-xl text-xs text-ink-secondary cursor-pointer select-none outline-none transition-[background-color,color] duration-150 ease-[var(--ease-silky)] data-[highlighted]:bg-surface-active data-[highlighted]:text-ink data-[selected]:text-ink data-[selected]:font-semibold",
    indicator: "w-3.5 h-3.5 text-accent shrink-0",
  },
  variants: {
    fullWidth: {
      true: {
        trigger: "w-full",
      },
    },
  },
});

export const switchVariants = tv({
  slots: {
    root: "w-11 h-6 rounded-full p-0.5 border transition-[background-color,border-color,transform] duration-[180ms] ease-[var(--ease-silky)] active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus focus-visible:ring-offset-2 focus-visible:ring-offset-canvas cursor-pointer shrink-0 flex items-center",
    thumb:
      "block w-5 h-5 rounded-full bg-ink shadow-sm transition-transform duration-[180ms] ease-[var(--ease-silky)]",
  },
  variants: {
    checked: {
      true: {
        root: "bg-success-solid border-success-border",
        thumb: "translate-x-5",
      },
      false: {
        root: "bg-ink/15 border-line",
        thumb: "translate-x-0",
      },
    },
  },
  defaultVariants: {
    checked: false,
  },
});

export const sliderVariants = tv({
  slots: {
    root: "relative flex items-center w-full touch-none select-none cursor-pointer",
    control: "flex items-center w-full",
    track: "relative h-1.5 w-full rounded-full bg-ink/15 overflow-hidden",
    indicator: "h-full rounded-full bg-accent",
    thumb:
      "block rounded-full bg-ink shadow-thumb transition-[transform,box-shadow] duration-150 ease-[var(--ease-silky)] hover:scale-110 active:scale-115 focus:outline-none focus-visible:ring-2 focus-visible:ring-focus focus-visible:ring-offset-2 focus-visible:ring-offset-canvas",
  },
  variants: {
    variant: {
      default: {
        root: "py-2",
        thumb: "w-3.5 h-3.5",
      },
      timeline: {
        root: "py-2.5",
        thumb: "w-3 h-3",
      },
    },
  },
  defaultVariants: {
    variant: "default",
  },
});

export const progressVariants = tv({
  slots: {
    root: "w-full",
    track: "w-full bg-surface-active overflow-hidden",
    indicator:
      "h-full bg-accent transition-[width] duration-200 ease-[var(--ease-silky)]",
  },
  variants: {
    size: {
      sm: {
        track: "h-1",
      },
      md: {
        track: "h-1.5 rounded-full",
        indicator: "rounded-full",
      },
    },
  },
  defaultVariants: {
    size: "sm",
  },
});

export const dialogVariants = tv({
  slots: {
    backdrop: "fixed inset-0",
    popup: "fixed focus:outline-none",
    header: "flex items-start justify-between gap-3",
    title: "text-sm font-bold text-ink",
    description: "text-xs text-ink-muted mt-0.5",
    close:
      "p-1 rounded-lg text-ink-subtle hover:text-ink hover:bg-surface-hover transition-[color,background-color,transform] duration-150 ease-[var(--ease-silky)] aether-press focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus cursor-pointer",
  },
  variants: {
    variant: {
      modal: {
        backdrop: "aether-dialog-backdrop z-50 bg-scrim backdrop-blur-md",
        popup:
          "aether-dialog-popup left-1/2 top-1/2 z-50 w-[calc(100%-2rem)] p-5 rounded-3xl bg-surface border border-line-strong shadow-modal space-y-4",
      },
      sheet: {
        backdrop:
          "aether-sheet-backdrop md:hidden z-40 bg-scrim/70 backdrop-blur-sm",
        popup:
          "aether-sheet-popup md:hidden inset-x-3 bottom-[calc(max(0.75rem,env(safe-area-inset-bottom))+4.25rem)] z-40 p-3 rounded-3xl bg-surface/95 backdrop-blur-2xl border border-line-strong shadow-popover",
      },
    },
  },
  defaultVariants: {
    variant: "modal",
  },
});

export const popoverVariants = tv({
  slots: {
    popup:
      "aether-popover p-4 rounded-2xl bg-surface/95 backdrop-blur-2xl border border-line-strong space-y-2 shadow-popover focus:outline-none",
    title: "font-mono text-[10px] uppercase text-ink-subtle",
    item: "w-full text-left px-2.5 py-1.5 rounded-lg text-xs transition-[background-color,color,transform] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
    streamCard:
      "w-full text-left p-2.5 rounded-xl border text-xs transition-[background-color,border-color,transform] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
  },
  variants: {
    active: {
      true: {
        item: "bg-ink text-canvas font-semibold",
        streamCard: "bg-surface-active border-focus",
      },
      false: {
        item: "text-ink-secondary hover:bg-surface-active",
        streamCard: "bg-canvas border-line hover:border-line-hover",
      },
    },
  },
  defaultVariants: {
    active: false,
  },
});

export const tooltipVariants = tv({
  slots: {
    popup:
      "aether-tooltip px-2.5 py-1 rounded-lg bg-surface-elevated/95 backdrop-blur-xl border border-line-strong text-[11px] font-medium text-ink shadow-tooltip whitespace-nowrap pointer-events-none",
  },
});

export const segmentedTabsVariants = tv({
  slots: {
    list: "relative p-1 bg-surface border border-line",
    tab: "relative z-10 inline-flex items-center justify-center font-semibold text-ink-muted hover:text-ink transition-[color,transform] duration-150 ease-[var(--ease-silky)] aether-press cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
    overlay:
      "aether-segmented-active pointer-events-none absolute inset-0 z-20 p-1 bg-accent [clip-path:inset(0_100%_0_0)]",
    overlayTab:
      "inline-flex items-center justify-center font-semibold text-on-accent",
  },
  variants: {
    layout: {
      grid: {
        list: "grid gap-1.5",
        overlay: "grid gap-1.5",
      },
      inline: {
        list: "inline-flex items-center gap-1",
        overlay: "inline-flex items-center gap-1",
      },
    },
    size: {
      sm: {
        list: "rounded-xl",
        tab: "p-1.5 rounded-lg",
        overlayTab: "p-1.5 rounded-lg",
      },
      md: {
        list: "rounded-2xl",
        tab: "py-2 px-3 text-xs rounded-xl",
        overlayTab: "py-2 px-3 text-xs rounded-xl",
      },
    },
    pill: {
      true: {
        list: "rounded-full",
        tab: "px-3 py-1 text-[11px] rounded-full",
        overlayTab: "px-3 py-1 text-[11px] rounded-full",
      },
    },
  },
  defaultVariants: {
    layout: "inline",
    size: "sm",
  },
});

export const holdButtonVariants = tv({
  slots: {
    root: "aether-hold-btn relative overflow-hidden inline-flex items-center justify-center shrink-0 whitespace-nowrap gap-2 rounded-xl bg-danger-soft border border-danger-border text-danger hover:bg-danger-hover font-semibold cursor-pointer disabled:opacity-45 disabled:pointer-events-none select-none focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-danger focus-visible:ring-offset-2 focus-visible:ring-offset-canvas",
    label: "relative z-0 inline-flex items-center gap-1.5",
    fill: "aether-hold-fill pointer-events-none absolute inset-0 z-10 inline-flex items-center justify-center gap-1.5 bg-danger-solid text-ink",
  },
  variants: {
    size: {
      xs: { root: "px-3 py-1 text-[11px]" },
      sm: { root: "px-4 py-2 text-xs" },
    },
  },
  defaultVariants: {
    size: "xs",
  },
});

export const separatorVariants = tv({
  base: "bg-line shrink-0",
  variants: {
    orientation: {
      horizontal: "h-[1px] w-full",
      vertical: "w-[1px] h-full",
    },
  },
  defaultVariants: {
    orientation: "horizontal",
  },
});

export const avatarVariants = tv({
  slots: {
    root: "rounded-full bg-canvas border font-bold flex items-center justify-center shrink-0 overflow-hidden select-none",
    image: "w-full h-full object-cover",
    fallback: "flex items-center justify-center w-full h-full",
  },
  variants: {
    size: {
      sm: { root: "w-7 h-7 text-[10px]" },
      md: { root: "w-9 h-9 text-xs" },
      lg: { root: "w-11 h-11 text-sm border-2" },
    },
  },
  defaultVariants: {
    size: "sm",
  },
});

export const mediaCardVariants = tv({
  slots: {
    root: "group relative text-left space-y-2 aether-press-subtle rounded-2xl",
    glow: "aether-poster-glow pointer-events-none absolute inset-0 rounded-2xl",
    frame:
      "aether-poster-frame relative aspect-[2/3] rounded-2xl overflow-hidden bg-surface isolate",
    playOverlay:
      "aether-play-overlay pointer-events-none absolute inset-0 bg-canvas/35 flex items-center justify-center",
    playBadge:
      "aether-play-badge aether-press pointer-events-auto relative z-20 w-11 h-11 rounded-full bg-surface-elevated/80 backdrop-blur-md border border-line-hover text-ink hover:bg-accent hover:text-on-accent hover:border-transparent flex items-center justify-center shadow-elevated transition-[background-color,color,border-color,transform] duration-150 ease-[var(--ease-silky)] cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus",
  },
  variants: {
    tvMode: {
      true: {
        root: "focus-within:scale-105",
        frame:
          "group-hover:border-focus group-focus-within:border-focus group-hover:ring-2 group-hover:ring-focus group-focus-within:ring-2 group-focus-within:ring-focus",
      },
    },
  },
});

export const skeletonVariants = tv({
  base: "aether-skeleton",
  variants: {
    shape: {
      poster: "aspect-[2/3] rounded-2xl",
      card: "h-40 rounded-3xl",
      hero: "h-[340px] md:h-[460px] rounded-3xl border border-line-subtle",
      row: "h-32 rounded-3xl",
    },
  },
  defaultVariants: {
    shape: "card",
  },
});
