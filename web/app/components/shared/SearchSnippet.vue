<script setup lang="ts">
import { MessageSquare, Paperclip, AlignLeft } from "lucide-vue-next";
import type { SnippetPart, SearchMatchSource } from "~/types";

const props = withDefaults(
  defineProps<{
    parts: SnippetPart[];
    source?: SearchMatchSource;
    author?: string;
    lines?: 1 | 2;
  }>(),
  { source: undefined, author: undefined, lines: 1 }
);

const icon = computed(() => {
  if (props.source === "comment") return MessageSquare;
  if (props.source === "attachment") return Paperclip;
  if (props.source === "description") return AlignLeft;
  return null;
});
</script>

<template>
  <p
    class="flex min-w-0 items-start gap-1.5 text-xs text-muted-foreground"
    :title="parts.map((p) => p.text).join('')"
  >
    <component :is="icon" v-if="icon" class="mt-0.5 size-3 shrink-0" />
    <span :class="lines === 2 ? 'line-clamp-2' : 'truncate'">
      <span v-if="author" class="font-medium text-foreground/80">{{ author }}: </span>
      <template v-for="(part, i) in parts" :key="i">
        <mark v-if="part.match" class="rounded-sm bg-amber-500/20 px-0.5 text-foreground">{{ part.text }}</mark>
        <template v-else>{{ part.text }}</template>
      </template>
    </span>
  </p>
</template>
