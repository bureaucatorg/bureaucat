<script setup lang="ts">
import type { TaskPullRequest } from "~/types";
import { GIT_PROVIDER_LABELS } from "~/types";

const props = defineProps<{
  projectKey: string;
  taskNum: number;
}>();

const { listTaskPullRequests } = useGit();

const pullRequests = ref<TaskPullRequest[]>([]);
const connected = ref(false);

async function load() {
  const result = await listTaskPullRequests(props.projectKey, props.taskNum);
  if (result.success && result.data) {
    pullRequests.value = result.data.pull_requests;
    connected.value = result.data.connected;
  }
}

watch(() => [props.projectKey, props.taskNum], load, { immediate: true });

defineExpose({ reload: load });

// A task moved out of a connection's scope keeps showing its links.
const visible = computed(() => connected.value || pullRequests.value.length > 0);
</script>

<template>
  <div v-if="visible" class="space-y-2">
    <p class="text-xs text-muted-foreground">Pull requests</p>
    <ul v-if="pullRequests.length" class="space-y-1.5">
      <li v-for="pr in pullRequests" :key="pr.id">
        <a
          :href="pr.url"
          target="_blank"
          rel="noopener noreferrer"
          class="group flex items-start gap-2 rounded-md text-sm"
          :title="`${GIT_PROVIDER_LABELS[pr.provider]} · ${pr.source_branch} → ${pr.target_branch} · ${pr.state}`"
        >
          <PullRequestStateIcon :state="pr.state" class="mt-0.5" />
          <span class="min-w-0">
            <span class="block truncate group-hover:underline">{{ pr.title }}</span>
            <span class="block truncate text-xs text-muted-foreground">
              {{ pr.repo }}#{{ pr.number }}
            </span>
          </span>
        </a>
      </li>
    </ul>
    <p v-else class="text-sm text-muted-foreground">
      None yet. Put <span class="font-mono text-xs">{{ projectKey }}-{{ taskNum }}</span> in a branch,
      PR title or description.
    </p>
  </div>
</template>
