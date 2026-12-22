<script setup lang="ts">
const { width, min, max, setWidth, resetWidth } = useAssistantWidth();

const KEY_STEP = 24;
const drag = ref<{ x: number; width: number } | null>(null);

function onPointerDown(e: PointerEvent) {
  if (e.button !== 0) return;
  e.preventDefault();
  (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  drag.value = { x: e.clientX, width: width.value };
}

function onPointerMove(e: PointerEvent) {
  if (drag.value) setWidth(drag.value.width + e.clientX - drag.value.x);
}
</script>

<template>
  <div
    role="separator"
    aria-orientation="vertical"
    aria-label="Resize assistant"
    :aria-valuenow="width"
    :aria-valuemin="min"
    :aria-valuemax="max"
    tabindex="0"
    title="Drag to resize, double-click to reset"
    class="group absolute inset-y-0 -right-1.5 z-10 hidden w-2.5 cursor-col-resize touch-none justify-center outline-none md:flex"
    @pointerdown="onPointerDown"
    @pointermove="onPointerMove"
    @lostpointercapture="drag = null"
    @dblclick="resetWidth"
    @keydown.left.prevent="setWidth(width - KEY_STEP)"
    @keydown.right.prevent="setWidth(width + KEY_STEP)"
  >
    <div
      class="h-full w-0.5 transition-colors group-hover:bg-primary/50 group-focus-visible:bg-primary"
      :class="drag && 'bg-primary/50'"
    />
  </div>
</template>
