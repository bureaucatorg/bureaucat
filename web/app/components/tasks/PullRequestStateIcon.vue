<script setup lang="ts">
import { GitMerge, GitPullRequest, GitPullRequestClosed, GitPullRequestDraft } from "lucide-vue-next";
import type { PullRequestState } from "~/types";

const props = defineProps<{ state: PullRequestState }>();

const icon = computed(
  () =>
    ({
      open: GitPullRequest,
      draft: GitPullRequestDraft,
      merged: GitMerge,
      closed: GitPullRequestClosed,
    })[props.state] ?? GitPullRequest
);

const color = computed(
  () =>
    ({
      open: "text-emerald-600 dark:text-emerald-500",
      draft: "text-muted-foreground",
      merged: "text-violet-600 dark:text-violet-400",
      closed: "text-red-600 dark:text-red-500",
    })[props.state] ?? "text-muted-foreground"
);
</script>

<template>
  <component :is="icon" class="size-3.5 shrink-0" :class="color" :aria-label="state" />
</template>
