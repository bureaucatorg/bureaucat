<script setup lang="ts">
import { Loader2 } from "lucide-vue-next";
import type { Task } from "~/types";

definePageMeta({
  middleware: ["auth"],
});

const route = useRoute();
const router = useRouter();

const projectKey = computed(() => route.params.key as string);
const taskNum = computed(() => parseInt(route.params.num as string));

const { currentProject, members, states, labels, getProject, listMembers, listStates, listLabels } = useProjects();

const task = ref<Task | null>(null);
useHead({
  title: computed(() =>
    task.value ? `${task.value.task_id} · ${task.value.title}` : `${projectKey.value}-${taskNum.value}`
  ),
});

const project = computed(() =>
  currentProject.value?.project_key === projectKey.value.toUpperCase() ? currentProject.value : null
);
const ready = ref(false);

function loadLists() {
  return Promise.all([listMembers(projectKey.value), listStates(projectKey.value), listLabels(projectKey.value)]);
}

onMounted(async () => {
  await Promise.all([project.value ? undefined : getProject(projectKey.value), loadLists()]);
  ready.value = true;
});
onDataChanged(loadLists);

function onMoved(payload: { targetKey: string; newTaskNumber?: number }) {
  if (payload.newTaskNumber !== undefined) {
    router.push(`/projects/${payload.targetKey}/tasks/${payload.newTaskNumber}`);
  }
}
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <Navbar />

    <main id="main-content" class="flex-1">
      <div class="mx-auto max-w-6xl px-6 py-8">
        <div v-if="!ready" class="flex items-center justify-center py-20">
          <Loader2 class="size-8 animate-spin text-muted-foreground" />
        </div>
        <TaskDetail
          v-else
          :project-key="projectKey"
          :task-num="taskNum"
          :project="project"
          :project-states="states"
          :members="members"
          :project-labels="labels"
          @loaded="task = $event"
          @deleted="router.push(`/projects/${projectKey}`)"
          @moved="onMoved"
        />
      </div>
    </main>
  </div>
</template>
