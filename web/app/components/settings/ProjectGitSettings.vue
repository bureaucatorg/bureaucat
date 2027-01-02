<script setup lang="ts">
import { Check, ChevronDown, Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { GitError, ProjectState } from "~/types";

const props = defineProps<{
  projectKey: string;
  states: ProjectState[];
  isAdmin: boolean;
}>();

const { getProjectGitSettings, updateProjectGitSettings } = useGit();

const loading = ref(true);
const saving = ref(false);
const autoClose = ref(false);
const closeStateId = ref<string | null>(null);
const errors = ref<GitError[]>([]);
const pickerOpen = ref(false);

const completedStates = computed(() => props.states.filter((s) => s.state_type === "completed"));
const closeState = computed(() => props.states.find((s) => s.id === closeStateId.value) ?? null);

async function load() {
  loading.value = true;
  const result = await getProjectGitSettings(props.projectKey);
  loading.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to load git settings");
    return;
  }
  autoClose.value = result.data.auto_close;
  closeStateId.value = result.data.close_state_id;
  errors.value = result.data.errors;
}

async function save(nextAutoClose: boolean, nextStateId: string | null) {
  saving.value = true;
  const result = await updateProjectGitSettings(props.projectKey, nextAutoClose, nextStateId);
  saving.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to save git settings");
    return;
  }
  autoClose.value = result.data.auto_close;
  closeStateId.value = result.data.close_state_id;
  errors.value = result.data.errors;
  toast.success("Git settings saved");
}

function toggleAutoClose(value: boolean) {
  const stateId = closeStateId.value ?? completedStates.value[0]?.id ?? null;
  if (value && !stateId) {
    toast.error("Add a completed state first");
    return;
  }
  save(value, stateId);
}

function pickState(state: ProjectState) {
  pickerOpen.value = false;
  save(autoClose.value, state.id);
}

function formatDate(value: string): string {
  return new Date(value).toLocaleString();
}

watch(() => props.projectKey, load, { immediate: true });
</script>

<template>
  <div class="space-y-4">
    <div>
      <h3 class="font-semibold">Git</h3>
      <p class="text-sm text-muted-foreground">
        Pull requests link to a task when its key (e.g. {{ projectKey }}-12) is in the branch, title or description.
        Forge connections are set up by workspace admins in the workspace's settings.
      </p>
    </div>

    <div v-if="loading" class="flex items-center justify-center py-6">
      <Loader2 class="size-5 animate-spin text-muted-foreground" />
    </div>

    <Card v-else>
      <CardContent class="space-y-4 pt-6">
        <div class="flex items-start justify-between gap-4">
          <div class="space-y-1">
            <Label for="git-auto-close">Close tasks when their pull requests are done</Label>
            <p class="text-sm text-muted-foreground">
              Once every linked pull request is merged or closed, and at least one was merged, the task moves to the
              state below. The workflow still applies: a move it doesn't allow is skipped and listed here.
            </p>
          </div>
          <Switch
            id="git-auto-close"
            :checked="autoClose"
            :disabled="!isAdmin || saving"
            @update:checked="toggleAutoClose"
          />
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="text-sm">Move to</p>
          <Popover v-model:open="pickerOpen">
            <PopoverTrigger as-child>
              <Button variant="outline" size="sm" class="min-w-40 justify-between" :disabled="!isAdmin || saving">
                <span class="flex items-center gap-2 truncate">
                  <span
                    v-if="closeState"
                    class="size-2.5 shrink-0 rounded-full"
                    :style="{ backgroundColor: schemeColor(closeState.color) }"
                  />
                  {{ closeState?.name ?? "Pick a state" }}
                </span>
                <ChevronDown class="size-3.5 opacity-50" />
              </Button>
            </PopoverTrigger>
            <PopoverContent align="end" class="w-56 p-0">
              <Command>
                <CommandInput placeholder="Search states..." />
                <CommandList>
                  <CommandEmpty>No completed state.</CommandEmpty>
                  <CommandGroup>
                    <CommandItem
                      v-for="state in completedStates"
                      :key="state.id"
                      :value="`${state.name} ${state.id}`"
                      @select="pickState(state)"
                    >
                      <Check class="size-3.5" :class="state.id === closeStateId ? 'opacity-100' : 'opacity-0'" />
                      <span class="size-2.5 shrink-0 rounded-full" :style="{ backgroundColor: schemeColor(state.color) }" />
                      <span class="truncate">{{ state.name }}</span>
                    </CommandItem>
                  </CommandGroup>
                </CommandList>
              </Command>
            </PopoverContent>
          </Popover>
        </div>

        <div v-if="errors.length" class="space-y-2 border-t pt-4">
          <p class="text-sm font-medium">Recent auto-close failures</p>
          <ul class="space-y-2">
            <li v-for="e in errors" :key="e.id" class="text-sm">
              <NuxtLink
                v-if="e.project_key && e.task_number"
                :to="`/projects/${e.project_key}/tasks/${e.task_number}`"
                class="font-mono text-xs hover:underline"
              >
                {{ e.task_id }}
              </NuxtLink>
              <span class="text-muted-foreground"> {{ e.message }}</span>
              <span class="block text-xs text-muted-foreground">{{ formatDate(e.created_at) }}</span>
            </li>
          </ul>
        </div>
      </CardContent>
    </Card>
  </div>
</template>
