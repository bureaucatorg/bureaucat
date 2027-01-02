<script setup lang="ts">
import { Plus, Trash2, Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { ProjectLabel } from "~/types";
import { LABEL_COLORS as presetColors } from "~/utils/labelColors";

const props = defineProps<{
  labels: ProjectLabel[];
  projectKey: string;
  isAdmin: boolean;
}>();

const emit = defineEmits<{
  refresh: [];
}>();

const { createLabel, updateLabel, deleteLabel } = useProjects();

const loading = ref(false);
const showCreateForm = ref(false);
const editingId = ref<string | null>(null);
const deletingId = ref<string | null>(null);

const newLabel = ref({
  name: "",
  color: "#3B82F6",
});

const editForm = ref({
  name: "",
  color: "",
});

async function handleCreate() {
  if (!newLabel.value.name.trim()) return;

  loading.value = true;
  const result = await createLabel(props.projectKey, {
    name: newLabel.value.name,
    color: newLabel.value.color,
  });
  loading.value = false;

  if (result.success) {
    toast.success("Label created");
    newLabel.value = { name: "", color: "#3B82F6" };
    showCreateForm.value = false;
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to create label");
  }
}

function startEdit(label: ProjectLabel) {
  editingId.value = label.id;
  editForm.value = { name: label.name, color: label.color };
}

function cancelEdit() {
  editingId.value = null;
  editForm.value = { name: "", color: "" };
}

async function handleUpdate() {
  if (!editingId.value || !editForm.value.name.trim()) return;

  loading.value = true;
  const result = await updateLabel(props.projectKey, editingId.value, {
    name: editForm.value.name,
    color: editForm.value.color,
  });
  loading.value = false;

  if (result.success) {
    toast.success("Label updated");
    cancelEdit();
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to update label");
  }
}

async function handleDelete(label: ProjectLabel) {
  deletingId.value = label.id;
  const result = await deleteLabel(props.projectKey, label.id);
  deletingId.value = null;

  if (result.success) {
    toast.success("Label deleted");
    if (editingId.value === label.id) cancelEdit();
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to delete label");
  }
}
</script>

<template>
  <AdminSection title="Labels" :description="isAdmin && labels.length ? 'Categorize tasks with custom labels. Click one to edit or delete it.' : 'Categorize tasks with custom labels.'">
    <template v-if="isAdmin && !showCreateForm" #action>
      <Button size="sm" variant="outline" @click="showCreateForm = true">
        <Plus class="size-3.5" />
        Add label
      </Button>
    </template>

    <form v-if="showCreateForm" class="space-y-4 rounded-md border p-3" @submit.prevent="handleCreate">
      <div class="space-y-1.5">
        <Label for="new-label-name">Name</Label>
        <Input id="new-label-name" v-model="newLabel.name" placeholder="Label name" :disabled="loading" />
      </div>
      <div class="space-y-2">
        <Label>Color</Label>
        <div class="flex flex-wrap gap-1.5">
          <button
            v-for="color in presetColors"
            :key="color"
            type="button"
            :aria-label="`Select color ${color}`"
            :aria-pressed="newLabel.color === color"
            class="size-5 rounded-full outline-none transition-shadow focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-card"
            :class="{ 'ring-2 ring-foreground ring-offset-2 ring-offset-card': newLabel.color === color }"
            :style="{ backgroundColor: schemeColor(color) }"
            @click="newLabel.color = color"
          />
        </div>
      </div>
      <div class="flex justify-end gap-2">
        <Button type="button" variant="outline" size="sm" :disabled="loading" @click="showCreateForm = false">
          Cancel
        </Button>
        <Button type="submit" size="sm" :disabled="loading || !newLabel.name.trim()">
          <Loader2 v-if="loading" class="size-3.5 animate-spin" />
          Create
        </Button>
      </div>
    </form>

    <p v-if="labels.length === 0 && !showCreateForm" class="text-sm text-muted-foreground">No labels yet.</p>
    <ul v-else-if="labels.length" class="flex flex-wrap gap-1.5">
      <li
        v-for="label in labels"
        :key="label.id"
        class="min-w-0 max-w-full"
        :class="{ 'w-full': editingId === label.id }"
      >
        <form
          v-if="editingId === label.id"
          class="my-1 flex flex-wrap items-center gap-3 rounded-md border p-3"
          @submit.prevent="handleUpdate"
          @keydown.esc="cancelEdit"
        >
          <Input
            v-model="editForm.name"
            aria-label="Label name"
            class="h-8 w-full sm:w-auto sm:min-w-40 sm:flex-1"
            :disabled="loading"
          />
          <div class="flex flex-wrap gap-1.5">
            <button
              v-for="color in presetColors"
              :key="color"
              type="button"
              :aria-label="`Select color ${color}`"
              :aria-pressed="editForm.color === color"
              class="size-5 rounded-full outline-none transition-shadow focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-card"
              :class="{ 'ring-2 ring-foreground ring-offset-2 ring-offset-card': editForm.color === color }"
              :style="{ backgroundColor: schemeColor(color) }"
              @click="editForm.color = color"
            />
          </div>
          <div class="flex w-full items-center gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              class="mr-auto text-destructive hover:text-destructive"
              :disabled="loading || deletingId === label.id"
              @click="handleDelete(label)"
            >
              <Loader2 v-if="deletingId === label.id" class="size-3.5 animate-spin" />
              <Trash2 v-else class="size-3.5" />
              Delete
            </Button>
            <Button type="button" variant="outline" size="sm" :disabled="loading" @click="cancelEdit">
              Cancel
            </Button>
            <Button type="submit" size="sm" :disabled="loading || !editForm.name.trim()">
              <Loader2 v-if="loading" class="size-3.5 animate-spin" />
              Save
            </Button>
          </div>
        </form>
        <component
          :is="isAdmin ? 'button' : 'span'"
          v-else
          :type="isAdmin ? 'button' : undefined"
          :aria-label="isAdmin ? `Edit ${label.name}` : undefined"
          class="block max-w-full truncate rounded px-2 py-1 text-xs font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring"
          :class="{ 'cursor-pointer transition-opacity hover:opacity-75': isAdmin }"
          :style="{ backgroundColor: schemeTint(label.color), color: schemeColor(label.color) }"
          @click="isAdmin && startEdit(label)"
        >
          {{ label.name }}
        </component>
      </li>
    </ul>
  </AdminSection>
</template>
