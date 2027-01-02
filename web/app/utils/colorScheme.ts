export const COLOR_SCHEMES = [
  { value: "default", label: "Default", description: "Standard colors" },
  { value: "deuteranopia", label: "Deuteranopia", description: "Red-green, green-blind" },
  { value: "protanopia", label: "Protanopia", description: "Red-green, red-blind" },
  { value: "tritanopia", label: "Tritanopia", description: "Blue-yellow" },
  { value: "achromatopsia", label: "Achromatopsia", description: "No color vision" },
] as const;

export type ColorScheme = (typeof COLOR_SCHEMES)[number]["value"];

// Preset hexes resolve to the active scheme's --scheme-* variable; any other color passes through.
export function schemeColor(color: string): string;
export function schemeColor(color: string | null | undefined): string | undefined;
export function schemeColor(color: string | null | undefined): string | undefined {
  if (!color) return undefined;
  if (!/^#[0-9a-f]{6}$/i.test(color)) return color;
  return `var(--scheme-${color.slice(1).toLowerCase()}, ${color})`;
}

export function schemeTint(color: string): string {
  return `color-mix(in srgb, ${schemeColor(color)} 12.5%, transparent)`;
}
