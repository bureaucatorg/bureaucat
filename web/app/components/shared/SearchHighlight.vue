<script setup lang="ts">
import type { SnippetPart } from "~/types";

defineProps<{ parts?: SnippetPart[]; text: string }>();
</script>

<template>
  <span v-if="parts?.length">
    <template v-for="(part, i) in parts" :key="i">
      <mark v-if="part.match" class="rounded-sm bg-amber-500/20 px-0.5 text-foreground">{{ part.text }}</mark>
      <template v-else>{{ part.text }}</template>
    </template>
  </span>
  <span v-else>{{ text }}</span>
</template>
