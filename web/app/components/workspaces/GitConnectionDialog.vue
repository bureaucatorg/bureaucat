<script setup lang="ts">
import { Check, ChevronDown, Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { GitConnection, GitProjectScope, GitProvider, Project, Workspace } from "~/types";
import { GIT_PROVIDER_LABELS } from "~/types";

const props = defineProps<{
  workspace: Workspace;
  connection?: GitConnection | null;
}>();

const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ saved: [connection: GitConnection] }>();

const { createConnection, updateConnection } = useGit();
const { listWorkspaceProjects } = useWorkspaces();

const providers = Object.keys(GIT_PROVIDER_LABELS) as GitProvider[];
const provider = ref<GitProvider>("github");
const name = ref("");
const scope = ref<GitProjectScope>("all");
const projectIds = ref<string[]>([]);
const projects = ref<Project[]>([]);
const pickerOpen = ref(false);
const saving = ref(false);

const isEdit = computed(() => !!props.connection);
const selectedProjects = computed(() => projects.value.filter((p) => projectIds.value.includes(p.id)));

watch(open, async (value) => {
  if (!value) return;
  provider.value = props.connection?.provider ?? "github";
  name.value = props.connection?.name ?? "";
  scope.value = props.connection?.project_scope ?? "all";
  projectIds.value = [...(props.connection?.project_ids ?? [])];
  const result = await listWorkspaceProjects(props.workspace.id, 1, 100);
  if (result.success && result.data) projects.value = result.data.projects ?? [];
});

function toggleProject(id: string) {
  projectIds.value = projectIds.value.includes(id)
    ? projectIds.value.filter((p) => p !== id)
    : [...projectIds.value, id];
}

async function submit() {
  saving.value = true;
  const body = {
    name: name.value.trim(),
    project_scope: scope.value,
    project_ids: scope.value === "all" ? [] : projectIds.value,
  };
  const result = props.connection
    ? await updateConnection(props.workspace.workspace_key, props.connection.id, body)
    : await createConnection(props.workspace.workspace_key, { ...body, provider: provider.value });
  saving.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to save connection");
    return;
  }
  toast.success(isEdit.value ? "Connection updated" : "Connection created");
  emit("saved", result.data);
  open.value = false;
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="sm:max-w-lg">
      <DialogHeader>
        <DialogTitle>{{ isEdit ? "Edit connection" : "New Git connection" }}</DialogTitle>
        <DialogDescription>
          One connection is one webhook endpoint. Point an organization, group, instance or repository webhook at it.
        </DialogDescription>
      </DialogHeader>

      <form class="space-y-5" @submit.prevent="submit">
        <div v-if="!isEdit" class="space-y-2">
          <Label>Provider</Label>
          <RadioGroup v-model="provider" class="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <Label
              v-for="p in providers"
              :key="p"
              :for="`git-provider-${p}`"
              class="flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 font-normal"
              :class="provider === p ? 'border-primary' : ''"
            >
              <RadioGroupItem :id="`git-provider-${p}`" :value="p" />
              {{ GIT_PROVIDER_LABELS[p] }}
            </Label>
          </RadioGroup>
        </div>

        <div class="space-y-2">
          <Label for="git-connection-name">Name</Label>
          <Input id="git-connection-name" v-model="name" placeholder="e.g. acme on GitHub" maxlength="100" required />
        </div>

        <div class="space-y-2">
          <Label>Projects</Label>
          <RadioGroup v-model="scope" class="gap-2">
            <div class="flex items-center gap-2">
              <RadioGroupItem id="git-scope-all" value="all" />
              <Label for="git-scope-all" class="font-normal">All projects in this workspace</Label>
            </div>
            <div class="flex items-center gap-2">
              <RadioGroupItem id="git-scope-only" value="only" />
              <Label for="git-scope-only" class="font-normal">Only the projects I pick</Label>
            </div>
            <div class="flex items-center gap-2">
              <RadioGroupItem id="git-scope-except" value="except" />
              <Label for="git-scope-except" class="font-normal">All except the projects I pick</Label>
            </div>
          </RadioGroup>

          <Popover v-if="scope !== 'all'" v-model:open="pickerOpen">
            <PopoverTrigger as-child>
              <Button variant="outline" class="w-full justify-between font-normal">
                <span class="truncate">
                  {{
                    selectedProjects.length
                      ? selectedProjects.map((p) => p.project_key).join(", ")
                      : "Pick projects"
                  }}
                </span>
                <ChevronDown class="size-3.5 opacity-50" />
              </Button>
            </PopoverTrigger>
            <PopoverContent align="start" class="w-[var(--reka-popover-trigger-width)] p-0">
              <Command>
                <CommandInput placeholder="Search projects..." />
                <CommandList>
                  <CommandEmpty>No project found.</CommandEmpty>
                  <CommandGroup>
                    <CommandItem
                      v-for="p in projects"
                      :key="p.id"
                      :value="`${p.project_key} ${p.name}`"
                      @select="toggleProject(p.id)"
                    >
                      <Check class="size-3.5" :class="projectIds.includes(p.id) ? 'opacity-100' : 'opacity-0'" />
                      <span class="font-mono text-xs text-muted-foreground">{{ p.project_key }}</span>
                      <span class="truncate">{{ p.name }}</span>
                    </CommandItem>
                  </CommandGroup>
                </CommandList>
              </Command>
            </PopoverContent>
          </Popover>
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" :disabled="saving" @click="open = false">Cancel</Button>
          <Button
            type="submit"
            :disabled="saving || !name.trim() || (scope !== 'all' && projectIds.length === 0)"
          >
            <Loader2 v-if="saving" class="mr-2 size-4 animate-spin" />
            {{ isEdit ? "Save" : "Create" }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
