<script setup lang="ts">
import { Maximize2, X } from "lucide-vue-next";
import type { Project, ProjectLabel, ProjectMember, ProjectState } from "~/types";

interface ProjectData {
  project: Project;
  states: ProjectState[];
  members: ProjectMember[];
  labels: ProjectLabel[];
}

const { target, closeTask, restoreTask } = useTaskPanel();
const { currentProject, states, members, labels } = useProjects();
const { canDock, docked } = useTaskPanelDocked();
const { width, min, max, setWidth, resetWidth } = useTaskPanelWidth();
const { visible: assistantVisible } = useAssistant();
const { getAuthHeader } = useAuth();
const route = useRoute();

const panel = ref<HTMLElement | null>(null);
const targetKey = computed(() => target.value?.projectKey.toUpperCase());
const pageKey = computed(() => (typeof route.params.key === "string" ? route.params.key.toUpperCase() : undefined));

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
const canEdit = computed(
  () => !!data.value && ["admin", "member"].includes(data.value.project.role ?? "") && !data.value.project.disabled
);
let returnFocusTo: HTMLElement | null = null;

restoreTask();
watch(targetKey, loadProjectData, { immediate: true });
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

// The open task belongs to the page it was opened from; tab and filter changes keep it.
watch(() => route.path, closeTask);

watch(assistantVisible, (visible) => {
  if (visible && !canDock.value) closeTask();
});

onUnmounted(closeTask);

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
    :aria-label="target.title"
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
    <header class="flex h-12 shrink-0 items-center gap-1 border-b pl-4 pr-2">
      <span class="min-w-0 flex-1 truncate font-mono text-xs text-muted-foreground">
        {{ target.projectKey }}-{{ target.taskNumber }}
      </span>
      <Button variant="ghost" size="sm" class="gap-1.5" as-child>
        <NuxtLink :to="`/projects/${target.projectKey}/tasks/${target.taskNumber}`">
          <Maximize2 class="size-3.5" />
          Open full page
        </NuxtLink>
      </Button>
      <Button variant="ghost" size="icon" title="Close" aria-label="Close task panel" @click="closeTask">
        <X class="size-4" />
      </Button>
    </header>
    <div :key="`${target.projectKey}-${target.taskNumber}`" class="min-h-0 flex-1 overflow-y-auto p-5">
      <TaskDetailCard
        class="@container"
        :project-key="target.projectKey"
        :task-number="target.taskNumber"
        :states="data?.states ?? []"
        :members="data?.members ?? []"
        :project-labels="data?.labels ?? []"
        :is-member="canEdit"
        @updated="notifyDataChanged"
      />
    </div>
  </aside>
</template>
