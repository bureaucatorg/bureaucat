<script setup lang="ts">
import { toast } from "vue-sonner";
import type { TaskLabel, ProjectLabel } from "~/types";
import { LABEL_COLORS, nextLabelColor } from "~/utils/labelColors";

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
const { createLabel, listLabels } = useProjects();

const MAX_LABEL_LENGTH = 50;

const loading = ref<string | null>(null);
const creating = ref(false);
const pickedColor = ref<string | null>(null);
const newLabelColor = computed(
  () => pickedColor.value ?? nextLabelColor(props.projectLabels)
);

// TaskLabel (chips) and ProjectLabel (dropdown) share this shape, keyed by id.
type TokenLabel = Pick<ProjectLabel, "id" | "name" | "color">;

const selectedTokens = computed<TokenLabel[]>(() => props.taskLabels);

// Labels not already on the task — the pool offered in the token dropdown.
const availableTokens = computed<TokenLabel[]>(() => {
  const usedIds = new Set(props.taskLabels.map((l) => l.id));
  return props.projectLabels.filter((l) => !usedIds.has(l.id));
});

function labelChipStyle(l: TokenLabel) {
  return { backgroundColor: l.color + "20", color: l.color };
}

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

function toggleColor(color: string) {
  pickedColor.value = pickedColor.value === color ? null : color;
}

function onSearch(query: string) {
  if (!query) pickedColor.value = null;
}

function canCreateLabel(name: string) {
  if (creating.value || name.length > MAX_LABEL_LENGTH) return false;
  const lower = name.toLowerCase();
  return ![...props.projectLabels, ...props.taskLabels].some(
    (l) => l.name.toLowerCase() === lower
  );
}

async function handleCreate(name: string) {
  creating.value = true;
  const result = await createLabel(props.projectKey, {
    name,
    color: newLabelColor.value,
  });
  if (result.success && result.data) {
    await handleAdd(result.data.id);
  } else {
    toast.error(result.error || "Failed to create label");
  }
  // Refresh on failure too: the name may have just been taken by someone else.
  await listLabels(props.projectKey);
  creating.value = false;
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

    <!-- Editable: Gmail-style token input -->
    <TokenSelect
      v-if="isMember"
      :selected="selectedTokens"
      :available="availableTokens"
      :get-key="(l) => l.id"
      :get-search-text="(l) => l.name"
      :chip-style="labelChipStyle"
      :chip-class="() => 'pl-2 pr-1 font-medium'"
      :pending-key="loading"
      :can-create="canCreateLabel"
      placeholder="Add or create labels..."
      empty-text="No labels found"
      @add="(l) => handleAdd(l.id)"
      @create="handleCreate"
      @search="onSearch"
      @remove="(l) => handleRemove(l.id)"
    >
      <template #chip="{ item: label }">
        <span class="truncate">{{ label.name }}</span>
      </template>
      <template #option="{ item: label }">
        <div
          class="size-3 shrink-0 rounded-full"
          :style="{ backgroundColor: label.color }"
        />
        {{ label.name }}
      </template>
      <template #create-icon>
        <div
          class="size-3 shrink-0 rounded-full"
          :style="{ backgroundColor: newLabelColor }"
        />
      </template>
      <template #create-options>
        <div class="flex flex-wrap gap-1.5 px-2 py-1.5">
          <button
            v-for="color in LABEL_COLORS"
            :key="color"
            type="button"
            :aria-label="`Select color ${color}`"
            :aria-pressed="pickedColor === color"
            class="size-5 rounded-full outline-none ring-offset-1 ring-offset-popover focus-visible:ring-2 focus-visible:ring-ring"
            :class="{ 'ring-2 ring-foreground': pickedColor === color }"
            :style="{ backgroundColor: color }"
            @click="toggleColor(color)"
          />
        </div>
      </template>
    </TokenSelect>

    <!-- Read-only view -->
    <div v-else class="flex flex-wrap items-center gap-2">
      <span
        v-for="label in taskLabels"
        :key="label.id"
        class="rounded-md px-2.5 py-1 text-sm font-medium"
        :style="{ backgroundColor: label.color + '20', color: label.color }"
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
