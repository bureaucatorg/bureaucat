<script setup lang="ts">
import { ArrowDown, ArrowUp, Trash2 } from "lucide-vue-next";

defineProps<{ first: boolean; last: boolean; disabled?: boolean }>();
const emit = defineEmits<{ move: [dir: -1 | 1]; remove: [] }>();
</script>

<template>
  <div class="ml-auto flex shrink-0 items-center sm:ml-0">
    <Button
      type="button"
      variant="ghost"
      size="icon"
      class="size-7"
      aria-label="Move up"
      :disabled="disabled || first"
      @click="emit('move', -1)"
    >
      <ArrowUp class="size-3.5" />
    </Button>
    <Button
      type="button"
      variant="ghost"
      size="icon"
      class="size-7"
      aria-label="Move down"
      :disabled="disabled || last"
      @click="emit('move', 1)"
    >
      <ArrowDown class="size-3.5" />
    </Button>
    <Button
      type="button"
      variant="ghost"
      size="icon"
      class="size-7 text-destructive hover:text-destructive"
      aria-label="Remove field"
      :disabled="disabled"
      @click="emit('remove')"
    >
      <Trash2 class="size-3.5" />
    </Button>
  </div>
</template>
