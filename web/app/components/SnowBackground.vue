<script setup lang="ts">
type Flake = { x: number; y: number; r: number; vy: number; sway: number; phase: number; alpha: number; angle: number; spin: number };

const SPRITE = 64;
const CRYSTAL_MIN_R = 1.3;

const colorMode = useColorMode();
const { festiveActive } = useFestive();
// WebKit stops painting the text caret in editors while this canvas is on the page.
const isWebKit = navigator.vendor.startsWith("Apple");
const active = computed(() => festiveActive.value && !isWebKit);
const isDark = computed(() => colorMode.value === "dark");
const canvas = ref<HTMLCanvasElement | null>(null);

let flakes: Flake[] = [];
let frame = 0;
let width = 0;
let height = 0;
let reducedMotion = false;
let sprite: HTMLCanvasElement | null = null;

function flakeColor() {
  return isDark.value ? "#ffffff" : "#1f8bff";
}

function makeSprite(color: string): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = c.height = SPRITE;
  const ctx = c.getContext("2d")!;
  const mid = SPRITE / 2;
  const arm = mid - 3;
  ctx.translate(mid, mid);
  ctx.strokeStyle = color;
  ctx.lineWidth = 3.5;
  ctx.lineCap = "round";
  for (let i = 0; i < 6; i++) {
    ctx.rotate(Math.PI / 3);
    ctx.beginPath();
    ctx.moveTo(0, 0);
    ctx.lineTo(0, -arm);
    for (const [at, len] of [[0.45, 0.28], [0.7, 0.2]] as const) {
      ctx.moveTo(0, -arm * at);
      ctx.lineTo(-arm * len, -arm * (at + len));
      ctx.moveTo(0, -arm * at);
      ctx.lineTo(arm * len, -arm * (at + len));
    }
    ctx.stroke();
  }
  return c;
}

function makeFlake(y?: number): Flake {
  return {
    x: Math.random() * width,
    y: y ?? Math.random() * height,
    r: 0.8 + Math.random() * 2,
    vy: 0.15 + Math.random() * 0.35,
    sway: 0.2 + Math.random() * 0.5,
    phase: Math.random() * Math.PI * 2,
    alpha: (0.15 + Math.random() * 0.3) * (isDark.value ? 1 : 1.2),
    angle: Math.random() * Math.PI * 2,
    spin: (Math.random() - 0.5) * 0.01,
  };
}

function resize() {
  const el = canvas.value;
  if (!el) return;
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  width = window.innerWidth;
  height = window.innerHeight;
  el.width = width * dpr;
  el.height = height * dpr;
  el.getContext("2d")?.setTransform(dpr, 0, 0, dpr, 0, 0);
  sprite = makeSprite(flakeColor());
  const count = Math.min(180, Math.round((width * height) / 11000));
  flakes = Array.from({ length: count }, () => makeFlake());
}

function draw(t: number) {
  const ctx = canvas.value?.getContext("2d");
  if (!ctx) return;
  ctx.clearRect(0, 0, width, height);
  ctx.fillStyle = flakeColor();
  for (const f of flakes) {
    if (!reducedMotion) {
      f.y += f.vy;
      f.x += Math.sin(t / 2000 + f.phase) * f.sway * 0.3;
      f.angle += f.spin;
      const edge = f.r * 3;
      if (f.y - edge > height) Object.assign(f, makeFlake(-edge));
      if (f.x > width + edge) f.x = -edge;
      else if (f.x < -edge) f.x = width + edge;
    }
    ctx.globalAlpha = f.alpha;
    if (f.r < CRYSTAL_MIN_R || !sprite) {
      ctx.beginPath();
      ctx.arc(f.x, f.y, f.r, 0, Math.PI * 2);
      ctx.fill();
      continue;
    }
    const size = f.r * 4.4;
    ctx.save();
    ctx.translate(f.x, f.y);
    ctx.rotate(f.angle);
    ctx.drawImage(sprite, -size / 2, -size / 2, size, size);
    ctx.restore();
  }
  if (!reducedMotion) frame = requestAnimationFrame(draw);
}

function start() {
  stop();
  reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  resize();
  frame = requestAnimationFrame(draw);
}

function stop() {
  cancelAnimationFrame(frame);
  frame = 0;
}

function onResize() {
  if (!active.value) return;
  resize();
  if (reducedMotion) draw(0);
}

watch(active, (on) => nextTick(() => (on ? start() : stop())));
watch(isDark, onResize);

onMounted(() => {
  window.addEventListener("resize", onResize);
  if (active.value) start();
});

onBeforeUnmount(() => {
  stop();
  window.removeEventListener("resize", onResize);
});
</script>

<template>
  <canvas v-if="active" ref="canvas" aria-hidden="true" class="pointer-events-none fixed inset-0 -z-10 size-full" />
</template>

