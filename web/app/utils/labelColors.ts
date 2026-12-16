export const LABEL_COLORS = [
  "#EF4444", "#F97316", "#EAB308", "#22C55E", "#10B981",
  "#3B82F6", "#6366F1", "#8B5CF6", "#EC4899", "#6B7280",
];

export function nextLabelColor(labels: { color: string }[]): string {
  const uses = (color: string) =>
    labels.filter((l) => l.color.toUpperCase() === color).length;
  return LABEL_COLORS.reduce((best, c) => (uses(c) < uses(best) ? c : best));
}
