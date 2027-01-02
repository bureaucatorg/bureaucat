<script setup lang="ts">
import { Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Workspace } from "~/types";

const props = defineProps<{
  workspace: Workspace;
}>();

const emit = defineEmits<{
  updated: [workspace: Workspace];
}>();

const { isGlobalAdmin, updateWorkspace, deleteWorkspace } = useWorkspaces();

const form = ref({ name: "", description: "" });
const saving = ref(false);

watch(
  () => props.workspace,
  (w) => {
    form.value = { name: w.name, description: w.description || "" };
  },
  { immediate: true }
);

const hasChanges = computed(
  () =>
    form.value.name !== props.workspace.name ||
    form.value.description !== (props.workspace.description || "")
);

async function save() {
  saving.value = true;
  const result = await updateWorkspace(props.workspace.workspace_key, {
    name: form.value.name,
    description: form.value.description,
  });
  saving.value = false;
  if (result.success && result.data) {
    toast.success("Workspace updated");
    emit("updated", { ...result.data, role: props.workspace.role });
  } else {
    toast.error(result.error || "Failed to update workspace");
  }
}

const confirmDelete = ref(false);
const deleting = ref(false);

async function handleDelete() {
  deleting.value = true;
  const result = await deleteWorkspace(props.workspace.workspace_key);
  deleting.value = false;
  if (result.success) {
    toast.success("Workspace deleted");
    confirmDelete.value = false;
    await navigateTo("/workspaces");
  } else {
    toast.error(result.error || "Failed to delete workspace");
  }
}
</script>

<template>
  <div class="space-y-8">
    <div class="space-y-4">
      <div>
        <h3 class="font-semibold">General</h3>
        <p class="text-sm text-muted-foreground">Basic workspace information</p>
      </div>

      <Card>
        <CardContent class="pt-6">
          <form class="space-y-4" @submit.prevent="save">
            <div class="space-y-2">
              <Label for="workspace-key">Workspace Key</Label>
              <Input id="workspace-key" :model-value="workspace.workspace_key" disabled class="font-mono" />
              <p class="text-xs text-muted-foreground">Cannot be changed after creation</p>
            </div>
            <div class="space-y-2">
              <Label for="workspace-name">Name</Label>
              <Input id="workspace-name" v-model="form.name" required :disabled="saving" />
            </div>
            <div class="space-y-2">
              <Label for="workspace-description">Description</Label>
              <Textarea id="workspace-description" v-model="form.description" rows="3" :disabled="saving" />
            </div>
            <div class="flex justify-end">
              <Button type="submit" :disabled="saving || !hasChanges || !form.name">
                <Loader2 v-if="saving" class="mr-2 size-4 animate-spin" />
                Save Changes
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>
    </div>

    <WorkspaceSharedFields :workspace="workspace" />

    <WorkspaceGitSettings :workspace="workspace" />

    <WorkspaceWebhooks :workspace="workspace" />

    <div v-if="isGlobalAdmin" class="space-y-4">
      <div>
        <h3 class="font-semibold text-destructive">Danger zone</h3>
        <p class="text-sm text-muted-foreground">Only global admins can delete workspaces</p>
      </div>

      <Card class="border-destructive/30">
        <CardContent class="flex flex-col gap-4 pt-6 sm:flex-row sm:items-center sm:justify-between">
          <div class="space-y-1">
            <Label>Delete workspace</Label>
            <p class="text-sm text-muted-foreground">
              A workspace that still has projects can't be deleted: move or delete them first.
            </p>
          </div>
          <Button variant="destructive" @click="confirmDelete = true">Delete</Button>
        </CardContent>
      </Card>
    </div>

    <Dialog v-model:open="confirmDelete">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Delete workspace?</DialogTitle>
          <DialogDescription>
            "{{ workspace.name }}" will be deleted and its members removed.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" :disabled="deleting" @click="confirmDelete = false">Cancel</Button>
          <Button variant="destructive" :disabled="deleting" @click="handleDelete">
            <Loader2 v-if="deleting" class="mr-2 size-4 animate-spin" />
            Delete
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
