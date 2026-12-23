<script setup lang="ts">
import type { ProjectState, ProjectMember, ProjectLabel } from "~/types";

const open = defineModel<boolean>("open", { required: true });

defineProps<{
  projectKey: string;
  taskNumber: number | null;
  title?: string;
  states?: ProjectState[];
  members?: ProjectMember[];
  labels?: ProjectLabel[];
  isMember?: boolean;
}>();

const emit = defineEmits<{ updated: [] }>();
</script>

<template>
  <Sheet v-model:open="open">
    <SheetContent class="w-full gap-0 overflow-y-auto p-6 pt-10 sm:max-w-3xl">
      <SheetTitle class="sr-only">{{ title || "Task details" }}</SheetTitle>
      <SheetDescription class="sr-only">Task details</SheetDescription>
      <TaskDetailCard
        v-if="taskNumber != null"
        :key="`${projectKey}-${taskNumber}`"
        :project-key="projectKey"
        :task-number="taskNumber"
        :states="states ?? []"
        :members="members ?? []"
        :project-labels="labels ?? []"
        :is-member="isMember ?? false"
        @updated="emit('updated')"
      />
    </SheetContent>
  </Sheet>
</template>
