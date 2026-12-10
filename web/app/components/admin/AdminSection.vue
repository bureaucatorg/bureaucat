<script setup lang="ts">
defineProps<{
  title: string;
  description?: string;
}>();
</script>

<template>
  <section class="overflow-hidden rounded-lg border bg-card text-card-foreground">
    <div class="space-y-4 p-4 sm:p-5">
      <div class="flex items-start justify-between gap-4">
        <div class="min-w-0 space-y-1">
          <h3 class="text-sm font-semibold leading-5">{{ title }}</h3>
          <p v-if="description || $slots.description" class="text-[13px] leading-5 text-muted-foreground">
            <slot name="description">{{ description }}</slot>
          </p>
        </div>
        <div v-if="$slots.action" class="flex shrink-0 items-center gap-2 pt-0.5">
          <slot name="action" />
        </div>
      </div>
      <slot />
    </div>
    <div
      v-if="$slots.footer || $slots.hint"
      class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t bg-muted/40 px-4 py-2.5 sm:px-5"
    >
      <p class="min-w-0 text-xs text-muted-foreground">
        <slot name="hint" />
      </p>
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <slot name="footer" />
      </div>
    </div>
  </section>
</template>
