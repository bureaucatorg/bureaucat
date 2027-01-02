<script setup lang="ts">
import { Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Project } from "~/types";

const props = defineProps<{
  project: Project;
}>();

const emit = defineEmits<{
  refresh: [];
}>();

const router = useRouter();
const { deleteProject, setProjectDisabled } = useProjects();

const togglingDisabled = ref(false);

const deleteLoading = ref(false);
const showDeleteConfirm = ref(false);

async function handleDelete() {
  deleteLoading.value = true;
  const result = await deleteProject(props.project.project_key);
  deleteLoading.value = false;

  if (result.success) {
    toast.success("Project deleted");
    router.push("/projects");
  } else {
    toast.error(result.error || "Failed to delete project");
  }
}

async function handleToggleDisabled(disabled: boolean) {
  togglingDisabled.value = true;
  const result = await setProjectDisabled(props.project.project_key, disabled);
  togglingDisabled.value = false;

  if (result.success) {
    toast.success(disabled ? "Project disabled" : "Project enabled");
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to update project");
  }
}
</script>

<template>
  <div class="space-y-4">
    <AdminSection
      title="Disable project"
      description="Make the project read-only. Tasks can't be created, edited, moved or commented on until it is re-enabled."
    >
      <template #action>
        <Switch
          :checked="project.disabled"
          :disabled="togglingDisabled"
          aria-label="Disable project"
          @update:checked="handleToggleDisabled"
        />
      </template>
    </AdminSection>

    <AdminSection
      class="border-destructive/50"
      title="Delete project"
      description="Permanently delete this project and all its data."
    >
      <template #action>
        <Button size="sm" variant="destructive" :disabled="deleteLoading" @click="showDeleteConfirm = true">
          Delete
        </Button>
      </template>
    </AdminSection>

    <Dialog v-model:open="showDeleteConfirm">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete project</DialogTitle>
          <DialogDescription>
            Are you sure you want to delete <strong>{{ project.name }}</strong>?
            This will permanently delete all tasks, comments, and activity logs.
            This action cannot be undone.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button
            size="sm"
            variant="outline"
            :disabled="deleteLoading"
            @click="showDeleteConfirm = false"
          >
            Cancel
          </Button>
          <Button
            size="sm"
            variant="destructive"
            :disabled="deleteLoading"
            @click="handleDelete"
          >
            <Loader2 v-if="deleteLoading" class="size-3.5 animate-spin" />
            Delete project
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
