<script setup lang="ts">
import { ChevronRight, Undo2, Unlink } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { TaskPullRequest } from "~/types";
import { GIT_PROVIDER_LABELS } from "~/types";

const props = defineProps<{
  projectKey: string;
  taskNum: number;
  canEdit: boolean;
}>();

const emit = defineEmits<{ changed: [] }>();

const { listTaskPullRequests, unlinkTaskPullRequest, restoreTaskPullRequest } = useGit();

const pullRequests = ref<TaskPullRequest[]>([]);
const unlinked = ref<TaskPullRequest[]>([]);
const connected = ref(false);
const unlinkedOpen = ref(false);
const busy = ref<string | null>(null);

async function load() {
  const result = await listTaskPullRequests(props.projectKey, props.taskNum);
  if (result.success && result.data) {
    pullRequests.value = result.data.pull_requests;
    unlinked.value = result.data.unlinked_pull_requests;
    connected.value = result.data.connected;
  }
}

async function setLinked(pr: TaskPullRequest, linked: boolean) {
  busy.value = pr.id;
  const action = linked ? restoreTaskPullRequest : unlinkTaskPullRequest;
  const result = await action(props.projectKey, props.taskNum, pr.id);
  if (!result.success) {
    busy.value = null;
    toast.error(result.error || "Failed to update pull request");
    return;
  }
  await load();
  busy.value = null;
  toast.success(linked ? "Pull request restored" : "Pull request unlinked");
  emit("changed");
}

watch(() => [props.projectKey, props.taskNum], load, { immediate: true });

defineExpose({ reload: load });

// A task moved out of a connection's scope keeps showing its links.
const visible = computed(() => connected.value || pullRequests.value.length > 0 || unlinked.value.length > 0);

function tooltip(pr: TaskPullRequest): string {
  return `${GIT_PROVIDER_LABELS[pr.provider]} · ${pr.source_branch} → ${pr.target_branch} · ${pr.state}`;
}
</script>

<template>
  <div v-if="visible" class="space-y-2">
    <p class="text-xs text-muted-foreground">Pull requests</p>
    <ul v-if="pullRequests.length" class="space-y-1.5">
      <li v-for="pr in pullRequests" :key="pr.id" class="group flex items-start gap-2 text-sm">
        <PullRequestStateIcon :state="pr.state" class="mt-0.5" />
        <a :href="pr.url" target="_blank" rel="noopener noreferrer" class="min-w-0 flex-1" :title="tooltip(pr)">
          <span class="block truncate hover:underline">{{ pr.title }}</span>
          <span class="block truncate text-xs text-muted-foreground">{{ pr.repo }}#{{ pr.number }}</span>
        </a>
        <Button
          v-if="canEdit"
          variant="ghost"
          size="icon"
          class="size-6 shrink-0 opacity-100 md:opacity-0 md:group-hover:opacity-100 md:focus-visible:opacity-100"
          :disabled="busy !== null"
          aria-label="Unlink pull request"
          title="Unlink"
          @click="setLinked(pr, false)"
        >
          <Unlink class="size-3.5" />
        </Button>
      </li>
    </ul>
    <p v-else-if="unlinked.length" class="text-sm text-muted-foreground">None linked</p>
    <p v-else class="text-sm text-muted-foreground">
      None yet. Put <span class="font-mono text-xs">{{ projectKey }}-{{ taskNum }}</span> in a branch,
      PR title or description.
    </p>

    <Collapsible v-if="unlinked.length" v-model:open="unlinkedOpen">
      <CollapsibleTrigger class="flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground">
        <ChevronRight class="size-3.5 transition-transform" :class="unlinkedOpen ? 'rotate-90' : ''" />
        Unlinked ({{ unlinked.length }})
      </CollapsibleTrigger>
      <CollapsibleContent>
        <ul class="mt-1.5 space-y-1.5">
          <li v-for="pr in unlinked" :key="pr.id" class="flex items-start gap-2 text-sm text-muted-foreground">
            <PullRequestStateIcon :state="pr.state" class="mt-0.5 opacity-60" />
            <a :href="pr.url" target="_blank" rel="noopener noreferrer" class="min-w-0 flex-1" :title="tooltip(pr)">
              <span class="block truncate hover:underline">{{ pr.title }}</span>
              <span class="block truncate text-xs">{{ pr.repo }}#{{ pr.number }}</span>
            </a>
            <Button
              v-if="canEdit"
              variant="ghost"
              size="sm"
              class="h-6 shrink-0 px-2 text-xs"
              :disabled="busy !== null"
              @click="setLinked(pr, true)"
            >
              <Undo2 class="size-3.5" />
              Restore
            </Button>
          </li>
        </ul>
      </CollapsibleContent>
    </Collapsible>
  </div>
</template>
