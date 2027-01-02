<script setup lang="ts">
import { Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Project, MoveImpactMember } from "~/types";

const props = defineProps<{
  project: Project;
  isAdmin: boolean;
}>();

const emit = defineEmits<{
  refresh: [];
}>();

const { updateProject, getMoveProjectImpact, moveProjectToWorkspace } = useProjects();
const { user } = useAuth();
const { workspaces, listWorkspaces } = useWorkspaces();

const loading = ref(false);
const togglingPrivate = ref(false);
const movingWorkspace = ref(false);

// Only global admins may reassign a project's workspace (server-enforced).
const isGlobalAdmin = computed(() => user.value?.user_type === "admin");

// The workspace the project currently belongs to.
const currentWorkspace = computed(() =>
  workspaces.value.find((w) => w.id === props.project.workspace_id) ?? null
);

// Bound to the workspace <select>; defaults to the current workspace.
const selectedWorkspaceId = ref(props.project.workspace_id);

watch(
  () => props.project.workspace_id,
  (id) => {
    selectedWorkspaceId.value = id;
  }
);

const workspaceChanged = computed(
  () => selectedWorkspaceId.value !== props.project.workspace_id
);

onMounted(() => {
  if (workspaces.value.length === 0) listWorkspaces();
});

// Move confirmation dialog state. Opening the dialog previews which project
// members aren't in the destination workspace; the admin adds or drops them.
const showMoveDialog = ref(false);
const loadingImpact = ref(false);
const impactMembers = ref<MoveImpactMember[]>([]);
const missingMembers = ref<"add" | "drop">("add");

// The workspace selected in the <select>, resolved to a full object.
const pendingTarget = computed(() =>
  workspaces.value.find((w) => w.id === selectedWorkspaceId.value) ?? null
);

async function openMoveDialog() {
  if (!pendingTarget.value || !workspaceChanged.value) return;

  showMoveDialog.value = true;
  loadingImpact.value = true;
  impactMembers.value = [];
  missingMembers.value = "add";

  const result = await getMoveProjectImpact(
    props.project.project_key,
    pendingTarget.value.workspace_key
  );
  loadingImpact.value = false;

  if (result.success && result.data) {
    impactMembers.value = result.data.members;
  } else {
    toast.error(result.error || "Failed to load move impact");
  }
}

async function confirmMove() {
  const target = pendingTarget.value;
  if (!target) return;

  const affected = impactMembers.value.length;

  movingWorkspace.value = true;
  const result = await moveProjectToWorkspace(
    props.project.project_key,
    target.workspace_key,
    affected > 0 ? missingMembers.value : undefined
  );
  movingWorkspace.value = false;
  showMoveDialog.value = false;

  if (result.success) {
    const who = `${affected} member${affected === 1 ? "" : "s"}`;
    toast.success(
      affected === 0
        ? `Moved to "${target.name}"`
        : missingMembers.value === "add"
          ? `Moved to "${target.name}" and added ${who} to it`
          : `Moved to "${target.name}" and removed ${who} from the project`
    );
    emit("refresh");
  } else {
    selectedWorkspaceId.value = props.project.workspace_id;
    toast.error(result.error || "Failed to move project");
  }
}

async function handleTogglePrivate(isPrivate: boolean) {
  togglingPrivate.value = true;
  const result = await updateProject(props.project.project_key, { is_private: isPrivate });
  togglingPrivate.value = false;

  if (result.success) {
    toast.success(isPrivate ? "Project is now private" : "Project is now open to the workspace");
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to update project");
  }
}

const form = ref({
  name: props.project.name,
  description: props.project.description || "",
});

watch(
  () => props.project,
  (p) => {
    form.value = {
      name: p.name,
      description: p.description || "",
    };
  },
  { immediate: true }
);

async function handleSave() {
  loading.value = true;
  const result = await updateProject(props.project.project_key, {
    name: form.value.name,
    description: form.value.description || undefined,
  });
  loading.value = false;

  if (result.success) {
    toast.success("Project updated");
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to update project");
  }
}

const hasChanges = computed(() => {
  return (
    form.value.name !== props.project.name ||
    form.value.description !== (props.project.description || "")
  );
});
</script>

<template>
  <div class="space-y-4">
    <AdminSection title="Details" description="How this project appears across Bureaucat.">
      <form id="project-details-form" class="space-y-4" @submit.prevent="handleSave">
        <div class="grid gap-4 sm:grid-cols-[10rem_1fr]">
          <div class="space-y-1.5">
            <Label for="project-key">Key</Label>
            <Input id="project-key" :model-value="project.project_key" disabled class="font-mono" />
          </div>
          <div class="space-y-1.5">
            <Label for="name">Name</Label>
            <Input
              id="name"
              v-model="form.name"
              :disabled="loading || !isAdmin || project.disabled"
            />
          </div>
        </div>
        <div class="space-y-1.5">
          <Label for="description">Description</Label>
          <Textarea
            id="description"
            v-model="form.description"
            rows="3"
            :disabled="loading || !isAdmin || project.disabled"
          />
        </div>
      </form>
      <template #hint>The key can't be changed after creation.</template>
      <template v-if="isAdmin" #footer>
        <Button
          type="submit"
          form="project-details-form"
          size="sm"
          :disabled="loading || !hasChanges || project.disabled"
        >
          <Loader2 v-if="loading" class="size-3.5 animate-spin" />
          Save
        </Button>
      </template>
    </AdminSection>

    <AdminSection v-if="isGlobalAdmin" title="Workspace" description="The workspace this project belongs to.">
      <Select v-model="selectedWorkspaceId" :disabled="movingWorkspace">
        <SelectTrigger id="workspace" class="w-full sm:max-w-xs" aria-label="Workspace">
          <SelectValue placeholder="Select a workspace" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="w in workspaces" :key="w.id" :value="w.id">
            {{ w.name }}
          </SelectItem>
        </SelectContent>
      </Select>
      <template #hint>
        Only members of the new workspace keep access. You choose what happens to the others before moving.
      </template>
      <template #footer>
        <Button size="sm" :disabled="!workspaceChanged || movingWorkspace" @click="openMoveDialog">
          Move
        </Button>
      </template>
    </AdminSection>
    <AdminSection
      v-else
      title="Workspace"
      description="Only a global admin can move this project to another workspace."
    >
      <template #action>
        <span class="text-sm font-medium">{{ currentWorkspace?.name || "—" }}</span>
      </template>
    </AdminSection>

    <AdminSection v-if="isAdmin" title="Private project">
      <template #description>
        Only project members and workspace admins can open it. When off, everyone in
        "{{ currentWorkspace?.name || "the workspace" }}" can read it as a guest.
      </template>
      <template #action>
        <Switch
          :checked="project.is_private"
          :disabled="togglingPrivate"
          aria-label="Private project"
          @update:checked="handleTogglePrivate"
        />
      </template>
    </AdminSection>

    <Dialog v-model:open="showMoveDialog">
      <DialogContent class="max-h-[85vh] overflow-y-auto sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Move to "{{ pendingTarget?.name }}"</DialogTitle>
          <DialogDescription>
            Only members of "{{ pendingTarget?.name }}" can access its projects.
          </DialogDescription>
        </DialogHeader>

        <div class="space-y-4 py-2">
          <div v-if="loadingImpact" class="flex items-center gap-2 text-sm text-muted-foreground">
            <Loader2 class="size-4 animate-spin" />
            Checking who's affected…
          </div>

          <template v-else>
            <p v-if="impactMembers.length === 0" class="text-sm text-muted-foreground">
              All project members are already in this workspace. Nothing else
              changes.
            </p>

            <template v-else>
              <p class="text-sm">
                <span class="font-medium">{{ impactMembers.length }}</span>
                project member{{ impactMembers.length === 1 ? " isn't" : "s aren't" }} in
                "{{ pendingTarget?.name }}".
              </p>

              <div class="max-h-48 overflow-y-auto rounded-md border">
                <ul class="divide-y">
                  <li
                    v-for="m in impactMembers"
                    :key="m.user_id"
                    class="px-3 py-2 text-sm"
                  >
                    <span class="font-medium">{{ m.first_name }} {{ m.last_name }}</span>
                    <span class="break-all text-muted-foreground"> · {{ m.email }}</span>
                  </li>
                </ul>
              </div>

              <RadioGroup v-model="missingMembers" class="gap-3">
                <div class="flex items-start gap-2">
                  <RadioGroupItem id="move-add" value="add" class="mt-0.5" />
                  <Label for="move-add" class="font-normal leading-snug">
                    Add them to
                    "{{ pendingTarget?.name }}" so they keep access
                  </Label>
                </div>
                <div class="flex items-start gap-2">
                  <RadioGroupItem id="move-drop" value="drop" class="mt-0.5" />
                  <Label for="move-drop" class="font-normal leading-snug">
                    Remove them from this project
                  </Label>
                </div>
              </RadioGroup>
            </template>
          </template>
        </div>

        <DialogFooter>
          <Button size="sm" variant="outline" :disabled="movingWorkspace" @click="showMoveDialog = false">
            Cancel
          </Button>
          <Button size="sm" :disabled="movingWorkspace || loadingImpact" @click="confirmMove">
            <Loader2 v-if="movingWorkspace" class="size-3.5 animate-spin" />
            Move project
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
