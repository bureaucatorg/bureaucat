<script setup lang="ts">
import { Maximize2, X } from "lucide-vue-next";
import type { Project, ProjectLabel, ProjectMember, ProjectState } from "~/types";

interface ProjectData {
  project: Project;
  states: ProjectState[];
  members: ProjectMember[];
  labels: ProjectLabel[];
}

const { target, openTask, closeTask } = useTaskPanel();
const { currentProject, states, members, labels } = useProjects();
const { canDock, docked } = useTaskPanelDocked();
const { width, min, max, setWidth, resetWidth } = useTaskPanelWidth();
const { visible: assistantVisible } = useAssistant();
const { getAuthHeader } = useAuth();
const router = useRouter();

const panel = ref<HTMLElement | null>(null);
const targetKey = computed(() => target.value?.projectKey);
const pageKey = computed(() => {
  const { key } = router.currentRoute.value.params;
  return typeof key === "string" ? key.toUpperCase() : undefined;
});

// Pages outside a project (the dashboard) have no project data, so the panel loads its own.
const loaded = shallowRef<ProjectData | null>(null);

async function loadProjectData() {
  const key = targetKey.value;
  if (!key || pageKey.value) return;
  const get = async (path = "") => {
    const res = await fetch(`/api/v1/projects/${key}${path}`, { headers: getAuthHeader() });
    if (!res.ok) throw new Error(res.statusText);
    return res.json();
  };
  try {
    const [project, states, members, labels] = await Promise.all([get(), get("/states"), get("/members"), get("/labels")]);
    if (key === targetKey.value) loaded.value = { project, states, members, labels };
  } catch {
    // The task stays read-only.
  }
}

// On a project page, tasks from other projects are read-only.
const data = computed<ProjectData | null>(() => {
  const source = pageKey.value
    ? currentProject.value && {
        project: currentProject.value,
        states: states.value,
        members: members.value,
        labels: labels.value,
      }
    : loaded.value;
  return source && source.project.project_key === targetKey.value ? source : null;
});
let returnFocusTo: HTMLElement | null = null;

watch([targetKey, pageKey], loadProjectData, { immediate: true });
onDataChanged(loadProjectData);

watch(target, async (next) => {
  if (!next) {
    if (returnFocusTo?.isConnected) returnFocusTo.focus({ preventScroll: true });
    returnFocusTo = null;
    return;
  }
  const active = document.activeElement;
  if (active instanceof HTMLElement && !panel.value?.contains(active)) returnFocusTo = active;
  await nextTick();
  panel.value?.focus({ preventScroll: true });
});

watch(assistantVisible, (visible) => {
  if (visible && !canDock.value) closeTask({ replace: true });
});

// Replaced rather than pushed, so going back doesn't land on a task that is no longer there.
function onDeleted() {
  closeTask({ replace: true });
  notifyDataChanged();
}

function onMoved(payload: { targetKey: string; newTaskNumber?: number }) {
  if (payload.newTaskNumber === undefined) closeTask({ replace: true });
  else openTask(payload.targetKey, payload.newTaskNumber, { replace: true });
  notifyDataChanged();
}

function onEscape(e: KeyboardEvent) {
  const el = e.target as HTMLElement;
  if (e.defaultPrevented || el.isContentEditable || ["INPUT", "TEXTAREA"].includes(el.tagName)) return;
  closeTask();
}
</script>

<template>
  <aside
    v-if="target"
    ref="panel"
    tabindex="-1"
    class="fixed inset-y-0 right-0 z-40 flex flex-col border-l bg-background outline-none"
    :class="!docked && 'left-12'"
    :style="docked ? { width: `${width}px` } : undefined"
    :aria-label="`Task ${target.projectKey}-${target.taskNumber}`"
    @keydown.esc="onEscape"
  >
    <PanelResizeHandle
      v-if="docked"
      edge="left"
      label="Resize task panel"
      :width="width"
      :min="min"
      :max="max"
      @resize="setWidth"
      @reset="resetWidth"
    />
    <header class="flex h-12 shrink-0 items-center justify-end gap-1 border-b px-2">
      <Button variant="ghost" size="sm" class="gap-1.5" as-child>
        <NuxtLink :to="`/projects/${target.projectKey}/tasks/${target.taskNumber}`">
          <Maximize2 class="size-3.5" />
          Open full page
        </NuxtLink>
      </Button>
      <Button variant="ghost" size="icon" title="Close" aria-label="Close task panel" @click="closeTask()">
        <X class="size-4" />
      </Button>
    </header>
    <div :key="`${target.projectKey}-${target.taskNumber}`" class="min-h-0 flex-1 overflow-y-auto px-5 pb-5">
      <TaskDetail
        :project-key="target.projectKey"
        :task-num="target.taskNumber"
        :project="data?.project ?? null"
        :project-states="data?.states"
        :members="data?.members"
        :project-labels="data?.labels"
        in-panel
        @updated="notifyDataChanged"
        @deleted="onDeleted"
        @moved="onMoved"
      />
    </div>
  </aside>
</template>
