<script setup lang="ts">
import { Plus, Trash2, Loader2, Star } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { ProjectState, StateType } from "~/types";

const props = defineProps<{
  states: ProjectState[];
  projectKey: string;
  isAdmin: boolean;
}>();

const emit = defineEmits<{
  refresh: [];
  openWorkflow: [];
}>();

const { workflows, getWorkflow } = useWorkflow();
onMounted(() => getWorkflow(props.projectKey));
const workflowEnabled = computed(() => !!workflows[props.projectKey]?.enabled);

const { createState, updateState, setDefaultState, deleteState } = useProjects();

const loading = ref(false);
const showCreateForm = ref(false);
const editingId = ref<string | null>(null);
const deletingId = ref<string | null>(null);
const settingDefaultId = ref<string | null>(null);

const newState = ref({
  name: "",
  state_type: "unstarted" as StateType,
  color: "#3B82F6",
});

const stateTypes: { value: StateType; label: string }[] = [
  { value: "backlog", label: "Backlog" },
  { value: "unstarted", label: "Unstarted" },
  { value: "started", label: "Started" },
  { value: "completed", label: "Completed" },
  { value: "cancelled", label: "Cancelled" },
];

const presetColors = [
  "#6B7280", "#EF4444", "#F97316", "#EAB308", "#22C55E",
  "#10B981", "#3B82F6", "#8B5CF6", "#EC4899", "#14B8A6",
];

// Group states by type
const groupedStates = computed(() => {
  const groups: Record<string, ProjectState[]> = {};
  for (const type of stateTypes) {
    groups[type.value] = props.states
      .filter((s) => s.state_type === type.value)
      .sort((a, b) => a.position - b.position);
  }
  return groups;
});

async function handleCreate() {
  if (!newState.value.name.trim()) return;

  loading.value = true;
  const result = await createState(props.projectKey, {
    name: newState.value.name,
    state_type: newState.value.state_type,
    color: newState.value.color,
  });
  loading.value = false;

  if (result.success) {
    toast.success("State created");
    newState.value = { name: "", state_type: "unstarted", color: "#3B82F6" };
    showCreateForm.value = false;
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to create state");
  }
}

async function handleUpdate(state: ProjectState, updates: { name?: string; color?: string }) {
  loading.value = true;
  const result = await updateState(props.projectKey, state.id, updates);
  loading.value = false;

  if (result.success) {
    toast.success("State updated");
    editingId.value = null;
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to update state");
  }
}

async function handleSetDefault(state: ProjectState) {
  if (state.is_default) return;

  settingDefaultId.value = state.id;
  const result = await setDefaultState(props.projectKey, state.id);
  settingDefaultId.value = null;

  if (result.success) {
    toast.success(`"${state.name}" is now the default state`);
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to set default state");
  }
}

async function handleDelete(state: ProjectState) {
  if (state.is_default) {
    toast.error("Cannot delete default state");
    return;
  }

  deletingId.value = state.id;
  const result = await deleteState(props.projectKey, state.id);
  deletingId.value = null;

  if (result.success) {
    toast.success("State deleted");
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to delete state");
  }
}
</script>

<template>
  <AdminSection title="Workflow states">
    <template #description>
      The states tasks can be in.
      <button type="button" class="underline underline-offset-2 hover:text-foreground" @click="emit('openWorkflow')">
        {{ workflowEnabled ? "Workflow rules are on" : "Set up workflow rules" }}
      </button>
    </template>
    <template v-if="isAdmin && !showCreateForm" #action>
      <Button size="sm" variant="outline" @click="showCreateForm = true">
        <Plus class="size-3.5" />
        Add state
      </Button>
    </template>

    <form v-if="showCreateForm" class="space-y-4 rounded-md border p-3" @submit.prevent="handleCreate">
      <div class="grid gap-4 sm:grid-cols-[1fr_10rem]">
        <div class="space-y-1.5">
          <Label for="new-state-name">Name</Label>
          <Input id="new-state-name" v-model="newState.name" placeholder="State name" :disabled="loading" />
        </div>
        <div class="space-y-1.5">
          <Label for="new-state-type">Type</Label>
          <Select v-model="newState.state_type" :disabled="loading">
            <SelectTrigger id="new-state-type" class="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem v-for="type in stateTypes" :key="type.value" :value="type.value">
                {{ type.label }}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>
      <div class="space-y-2">
        <Label>Color</Label>
        <div class="flex flex-wrap gap-1.5">
          <button
            v-for="color in presetColors"
            :key="color"
            type="button"
            :aria-label="`Select color ${color}`"
            :aria-pressed="newState.color === color"
            class="size-5 rounded-full outline-none transition-shadow focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-card"
            :class="{ 'ring-2 ring-foreground ring-offset-2 ring-offset-card': newState.color === color }"
            :style="{ backgroundColor: schemeColor(color) }"
            @click="newState.color = color"
          />
        </div>
      </div>
      <div class="flex justify-end gap-2">
        <Button type="button" variant="outline" size="sm" :disabled="loading" @click="showCreateForm = false">
          Cancel
        </Button>
        <Button type="submit" size="sm" :disabled="loading || !newState.name.trim()">
          <Loader2 v-if="loading" class="size-3.5 animate-spin" />
          Create
        </Button>
      </div>
    </form>

    <div class="divide-y rounded-md border">
      <div
        v-for="type in stateTypes"
        :key="type.value"
        class="px-3 py-1.5 sm:grid sm:grid-cols-[7rem_minmax(0,1fr)] sm:gap-3"
      >
        <h4 class="text-xs font-medium leading-8 text-muted-foreground">{{ type.label }}</h4>
        <p v-if="!groupedStates[type.value]?.length" class="text-xs leading-8 text-muted-foreground">None</p>
        <ul v-else>
          <li v-for="state in groupedStates[type.value]" :key="state.id" class="flex min-h-8 items-center gap-2">
            <span class="size-2.5 shrink-0 rounded-full" :style="{ backgroundColor: schemeColor(state.color) }" />
            <span class="min-w-0 flex-1 truncate text-sm">{{ state.name }}</span>
            <Badge v-if="state.is_default" variant="secondary" class="text-xs">Default</Badge>
            <Button
              v-else-if="isAdmin"
              variant="ghost"
              size="icon-sm"
              :aria-label="`Make ${state.name} the default state`"
              title="Make default"
              class="text-muted-foreground"
              :disabled="settingDefaultId === state.id"
              @click="handleSetDefault(state)"
            >
              <Loader2 v-if="settingDefaultId === state.id" class="size-3.5 animate-spin" />
              <Star v-else class="size-3.5" />
            </Button>
            <Button
              v-if="isAdmin && !state.is_default"
              variant="ghost"
              size="icon-sm"
              :aria-label="`Delete ${state.name}`"
              title="Delete state"
              class="text-muted-foreground hover:text-destructive"
              :disabled="deletingId === state.id"
              @click="handleDelete(state)"
            >
              <Loader2 v-if="deletingId === state.id" class="size-3.5 animate-spin" />
              <Trash2 v-else class="size-3.5" />
            </Button>
          </li>
        </ul>
      </div>
    </div>

    <template v-if="workflowEnabled" #hint>
      New states start with no transitions. Until you connect them in the Workflow tab, only admins can move tasks into them.
    </template>
  </AdminSection>
</template>
