<script setup lang="ts">
import { CornerDownRight } from "lucide-vue-next";
import type { Task } from "~/types";

const props = defineProps<{ task: Task }>();

const label = computed(() => {
  const { parent_hidden, parent_project_key, parent_task_number, project_key } = props.task;
  if (parent_hidden) return "Subtask";
  if (!parent_project_key || parent_project_key === project_key) return "";
  return `${parent_project_key}-${parent_task_number}`;
});

const title = computed(() =>
  props.task.parent_hidden
    ? "Subtask of a task in a project you can't access"
    : `Subtask of ${label.value}: ${props.task.parent_task_title ?? ""}`
);
</script>

<template>
  <span
    v-if="label"
    class="inline-flex max-w-full items-center gap-1 text-xs text-muted-foreground"
    :title="title"
  >
    <CornerDownRight class="size-3 shrink-0" />
    <span class="truncate" :class="{ 'font-mono': !task.parent_hidden }">{{ label }}</span>
  </span>
</template>
