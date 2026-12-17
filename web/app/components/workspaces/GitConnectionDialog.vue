<script setup lang="ts">
import { Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { GitConnection, GitProjectScope, GitProvider, Workspace } from "~/types";
import { GIT_PROVIDER_LABELS } from "~/types";

const props = defineProps<{
  workspace: Workspace;
  connection?: GitConnection | null;
}>();

const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ saved: [connection: GitConnection] }>();

const { createConnection, updateConnection } = useGit();

const providers = Object.keys(GIT_PROVIDER_LABELS) as GitProvider[];
const provider = ref<GitProvider>("github");
const name = ref("");
const scope = ref<GitProjectScope>("all");
const projectIds = ref<string[]>([]);
const saving = ref(false);

const isEdit = computed(() => !!props.connection);

watch(open, (value) => {
  if (!value) return;
  provider.value = props.connection?.provider ?? "github";
  name.value = props.connection?.name ?? "";
  scope.value = props.connection?.project_scope ?? "all";
  projectIds.value = [...(props.connection?.project_ids ?? [])];
});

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

        <ProjectScopePicker
          v-model:scope="scope"
          v-model:project-ids="projectIds"
          :workspace-id="workspace.id"
          id-prefix="git"
        />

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
