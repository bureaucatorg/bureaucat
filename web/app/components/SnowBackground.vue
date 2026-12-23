<script setup lang="ts">
type Flake = { x: number; y: number; r: number; alpha: number; angle: number };
type Layer = { tile: number; fall: number; sway: number; minR: number; maxR: number };

const GRID = 3;
const CRYSTAL_MIN_R = 1.3;
const LAYERS: Layer[] = [
  { tile: 420, fall: 35, sway: 11, minR: 0.8, maxR: 1.3 },
  { tile: 560, fall: 31, sway: 14, minR: 1.3, maxR: 2 },
  { tile: 700, fall: 25, sway: 17, minR: 2, maxR: 2.8 },
];

const colorMode = useColorMode();
const { festiveActive } = useFestive();
const isDark = computed(() => colorMode.value === "dark");

// One flake per grid cell, kept off the tile edges so none is cut at a seam.
function makeFlakes({ tile, minR, maxR }: Layer): Flake[] {
  const cell = tile / GRID;
  const pad = maxR * 2.5;
  return Array.from({ length: GRID * GRID }, (_, i) => ({
    x: (i % GRID) * cell + pad + Math.random() * (cell - pad * 2),
    y: Math.floor(i / GRID) * cell + pad + Math.random() * (cell - pad * 2),
    r: minR + Math.random() * (maxR - minR),
    alpha: 0.15 + Math.random() * 0.3,
    angle: Math.random() * 60,
  }));
}

function tileImage(tile: number, flakes: Flake[], dark: boolean): string {
  const color = dark ? "#ffffff" : "#1f8bff";
  const arms = [0, 60, 120, 180, 240, 300].map((deg) => `<use href="#arm" transform="rotate(${deg})"/>`).join("");
  const shapes = flakes
    .map(({ x, y, r, alpha, angle }) => {
      const opacity = alpha * (dark ? 1 : 1.2);
      if (r < CRYSTAL_MIN_R) return `<circle cx="${x}" cy="${y}" r="${r}" fill="${color}" opacity="${opacity}"/>`;
      return `<use href="#flake" transform="translate(${x} ${y}) rotate(${angle}) scale(${r * 2})" opacity="${opacity}"/>`;
    })
    .join("");
  const svg =
    `<svg xmlns="http://www.w3.org/2000/svg" width="${tile}" height="${tile}"><defs>` +
    `<path id="arm" d="M0 0V-1M-.28-.73L0-.45L.28-.73M-.2-.9L0-.7L.2-.9"/>` +
    `<g id="flake" fill="none" stroke="${color}" stroke-width=".12" stroke-linecap="round">${arms}</g>` +
    `</defs>${shapes}</svg>`;
  return `url("data:image/svg+xml,${encodeURIComponent(svg)}")`;
}

const layers = LAYERS.map((layer) => ({ ...layer, flakes: makeFlakes(layer) }));
const layerStyles = computed(() =>
  layers.map(({ tile, fall, sway, flakes }) => ({
    "--tile": `${tile}px`,
    "--fall": `${fall}s`,
    "--sway": `${sway}s`,
    backgroundImage: tileImage(tile, flakes, isDark.value),
  })),
);
</script>

<template>
  <div v-if="festiveActive" aria-hidden="true" class="pointer-events-none fixed inset-0 -z-10 overflow-hidden">
    <div v-for="(style, i) in layerStyles" :key="i" class="snow-layer" :style="style" />
  </div>
</template>

<style scoped>
.snow-layer {
  position: absolute;
  inset: calc(var(--tile) * -1) -16px 0;
  background-size: var(--tile) var(--tile);
  animation:
    snow-fall var(--fall) linear infinite,
    snow-sway var(--sway) ease-in-out infinite alternate;
}

@keyframes snow-fall {
  to {
    transform: translateY(var(--tile));
  }
}

@keyframes snow-sway {
  from {
    translate: -12px 0;
  }
  to {
    translate: 12px 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .snow-layer {
    animation: none;
  }
}
</style>
