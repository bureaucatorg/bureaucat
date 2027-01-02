<script setup lang="ts">
import { toast } from "vue-sonner";
import type { TaskLabel, ProjectLabel } from "~/types";

const props = defineProps<{
  taskLabels: TaskLabel[];
  projectKey: string;
  taskNum: number;
  projectLabels: ProjectLabel[];
  isMember: boolean;
}>();

const emit = defineEmits<{
  refresh: [];
}>();

const { addLabel, removeLabel } = useTasks();

const loading = ref<string | null>(null);

async function handleAdd(labelId: string) {
  loading.value = labelId;
  const result = await addLabel(props.projectKey, props.taskNum, labelId);
  loading.value = null;

  if (result.success) {
    toast.success("Label added");
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to add label");
  }
}

async function handleRemove(labelId: string) {
  loading.value = labelId;
  const result = await removeLabel(props.projectKey, props.taskNum, labelId);
  loading.value = null;

  if (result.success) {
    toast.success("Label removed");
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to remove label");
  }
}
</script>

<template>
  <div class="space-y-2">
    <p class="text-xs text-muted-foreground">Labels</p>

    <LabelPicker
      v-if="isMember"
      :project-key="projectKey"
      :selected="taskLabels"
      :labels="projectLabels"
      :pending-key="loading"
      @add="handleAdd"
      @remove="handleRemove"
    />

    <!-- Read-only view -->
    <div v-else class="flex flex-wrap items-center gap-2">
      <span
        v-for="label in taskLabels"
        :key="label.id"
        class="rounded-md px-2.5 py-1 text-sm font-medium"
        :style="{ backgroundColor: schemeTint(label.color), color: schemeColor(label.color) }"
      >
        {{ label.name }}
      </span>
      <span
        v-if="taskLabels.length === 0"
        class="text-sm text-muted-foreground"
      >
        No labels
      </span>
    </div>
  </div>
</template>
