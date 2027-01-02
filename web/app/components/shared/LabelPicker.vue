<script setup lang="ts">
import { toast } from "vue-sonner";
import type { ProjectLabel } from "~/types";
import { LABEL_COLORS, nextLabelColor } from "~/utils/labelColors";

type PickerLabel = Pick<ProjectLabel, "id" | "name" | "color">;

const props = defineProps<{
  projectKey: string;
  selected: PickerLabel[];
  labels: ProjectLabel[];
  pendingKey?: string | null;
  disabled?: boolean;
}>();

const emit = defineEmits<{
  add: [labelId: string];
  remove: [labelId: string];
  "update:labels": [labels: ProjectLabel[]];
}>();

const { createLabel, listLabels } = useProjects();

const MAX_LABEL_LENGTH = 50;

const creating = ref(false);
const pickedColor = ref<string | null>(null);
const newLabelColor = computed(() => pickedColor.value ?? nextLabelColor(props.labels));

const available = computed<PickerLabel[]>(() => {
  const used = new Set(props.selected.map((l) => l.id));
  return props.labels.filter((l) => !used.has(l.id));
});

function chipStyle(l: PickerLabel) {
  return { backgroundColor: schemeTint(l.color), color: schemeColor(l.color) };
}

function toggleColor(color: string) {
  pickedColor.value = pickedColor.value === color ? null : color;
}

function onSearch(query: string) {
  if (!query) pickedColor.value = null;
}

function canCreateLabel(name: string) {
  if (!props.projectKey || creating.value || name.length > MAX_LABEL_LENGTH) return false;
  const lower = name.toLowerCase();
  return ![...props.labels, ...props.selected].some((l) => l.name.toLowerCase() === lower);
}

async function handleCreate(name: string) {
  const key = props.projectKey;
  creating.value = true;
  const result = await createLabel(key, { name, color: newLabelColor.value });
  // Refresh on failure too: the name may have just been taken by someone else.
  const list = await listLabels(key);
  creating.value = false;
  if (!result.success) toast.error(result.error || "Failed to create label");
  if (key !== props.projectKey) return;

  if (list.data) emit("update:labels", list.data);
  else if (result.data) emit("update:labels", [...props.labels, result.data]);
  if (result.data) emit("add", result.data.id);
}
</script>

<template>
  <TokenSelect
    :selected="selected"
    :available="available"
    :get-key="(l) => l.id"
    :get-search-text="(l) => l.name"
    :chip-style="chipStyle"
    :chip-class="() => 'pl-2 pr-1 font-medium'"
    :pending-key="pendingKey"
    :disabled="disabled"
    :can-create="canCreateLabel"
    placeholder="Add or create labels..."
    empty-text="No labels found"
    @add="(l) => emit('add', l.id)"
    @create="handleCreate"
    @search="onSearch"
    @remove="(l) => emit('remove', l.id)"
  >
    <template #chip="{ item: label }">
      <span class="truncate">{{ label.name }}</span>
    </template>
    <template #option="{ item: label }">
      <div class="size-3 shrink-0 rounded-full" :style="{ backgroundColor: schemeColor(label.color) }" />
      {{ label.name }}
    </template>
    <template #create-icon>
      <div class="size-3 shrink-0 rounded-full" :style="{ backgroundColor: schemeColor(newLabelColor) }" />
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
          :style="{ backgroundColor: schemeColor(color) }"
          @click="toggleColor(color)"
        />
      </div>
    </template>
  </TokenSelect>
</template>
