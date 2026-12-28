export interface AccentPreset {
  id: string;
  name: string;
  value: string;
}

export const ACCENT_PRESETS: readonly AccentPreset[] = [
  { id: "pure-white", name: "Pure White", value: "oklch(1 0 0)" },
  { id: "ice-cyan", name: "Ice Cyan", value: "oklch(0.7535 0.139 232.66)" },
  { id: "amber-gold", name: "Amber Gold", value: "oklch(0.7686 0.1647 70.08)" },
  { id: "emerald", name: "Emerald", value: "oklch(0.6959 0.1491 162.48)" },
  { id: "crimson", name: "Crimson", value: "oklch(0.645 0.2154 16.44)" },
] as const;

export const DEFAULT_ACCENT = ACCENT_PRESETS[0].value;

const OKLCH_PATTERN = /^oklch\([0-9.%\s/]+\)$/;
const SAFE_COLOR_PATTERN = /^(?:oklch\([0-9.%\s/]+\)|#[0-9a-fA-F]{6})$/;

export function normalizeAccentColor(raw?: string | null): string {
  if (raw && OKLCH_PATTERN.test(raw.trim())) {
    return raw.trim();
  }
  return DEFAULT_ACCENT;
}

export function toSafeCssColor(
  raw?: string | null,
  fallback = "var(--color-info)",
): string {
  if (raw && SAFE_COLOR_PATTERN.test(raw.trim())) {
    return raw.trim();
  }
  return fallback;
}
