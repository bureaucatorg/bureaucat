<script setup lang="ts">
import { GripVertical } from "lucide-vue-next";

const props = defineProps<{
  label: string;
  width: number;
  min: number;
  max: number;
  // The panel edge the handle sits on.
  edge: "left" | "right";
}>();

const emit = defineEmits<{ resize: [width: number]; reset: [] }>();

const KEY_STEP = 24;
const direction = computed(() => (props.edge === "right" ? 1 : -1));
const drag = ref<{ x: number; width: number } | null>(null);

function onPointerDown(e: PointerEvent) {
  if (e.button !== 0) return;
  e.preventDefault();
  (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  drag.value = { x: e.clientX, width: props.width };
}

function onPointerMove(e: PointerEvent) {
  if (drag.value) emit("resize", drag.value.width + direction.value * (e.clientX - drag.value.x));
}
</script>

<template>
  <div
    role="separator"
    aria-orientation="vertical"
    :aria-label="label"
    :aria-valuenow="width"
    :aria-valuemin="min"
    :aria-valuemax="max"
    tabindex="0"
    title="Drag to resize, double-click to reset"
    class="group absolute inset-y-0 z-10 hidden w-2.5 cursor-col-resize touch-none justify-center outline-none md:flex"
    :class="edge === 'right' ? '-right-1.5' : '-left-1.5'"
    @pointerdown="onPointerDown"
    @pointermove="onPointerMove"
    @lostpointercapture="drag = null"
    @dblclick="emit('reset')"
    @keydown.left.prevent="emit('resize', width - direction * KEY_STEP)"
    @keydown.right.prevent="emit('resize', width + direction * KEY_STEP)"
  >
    <div
      class="h-full w-0.5 transition-colors group-hover:bg-primary/50 group-focus-visible:bg-primary"
      :class="drag && 'bg-primary/50'"
    />
    <div
      class="absolute left-1/2 top-1/2 flex h-7 w-5 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-md border bg-muted text-muted-foreground transition-colors group-hover:text-foreground group-focus-visible:border-primary group-focus-visible:text-foreground"
      :class="drag && 'text-foreground'"
    >
      <GripVertical class="size-3.5" aria-hidden="true" />
    </div>
  </div>
</template>
