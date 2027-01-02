import { createSharedComposable, useLocalStorage, useWindowSize } from "@vueuse/core";

interface TaskPanelTarget {
  projectKey: string;
  taskNumber: number;
  title: string;
}

// sessionStorage is per tab and survives a reload, but is not shared with newly opened tabs.
const OPEN_TASK_KEY = "bureaucat:task-panel";

const RAIL_WIDTH = 48;
const MIN_CONTENT_WIDTH = 320;
const MIN_DOCKED_WINDOW = 768;
const MIN_ASSISTANT_WIDTH = 320;
export const TASK_PANEL_MIN_WIDTH = 360;

const target = shallowRef<TaskPanelTarget | null>(null);
const revision = ref(0);

export function useTaskPanel() {
  function openTask(next: TaskPanelTarget) {
    target.value = next;
    try {
      sessionStorage.setItem(OPEN_TASK_KEY, JSON.stringify({ ...next, path: window.location.pathname }));
    } catch {}
  }

  function closeTask() {
    target.value = null;
    try {
      sessionStorage.removeItem(OPEN_TASK_KEY);
    } catch {}
  }

  // Reopens the task after a reload, only on the page it was opened from.
  function restoreTask() {
    try {
      const saved = JSON.parse(sessionStorage.getItem(OPEN_TASK_KEY) ?? "null");
      if (!saved) return;
      if (saved.path !== window.location.pathname) return closeTask();
      target.value = { projectKey: saved.projectKey, taskNumber: saved.taskNumber, title: saved.title };
    } catch {}
  }

  // For edits made on the page, so an open panel doesn't show old values.
  function refreshTask() {
    revision.value++;
  }

  function isTaskOpen(projectKey: string, taskNumber: number) {
    return target.value?.projectKey === projectKey && target.value.taskNumber === taskNumber;
  }

  return { target, revision, openTask, closeTask, restoreTask, refreshTask, isTaskOpen };
}

// The panel docks beside the page when there is room, and covers it otherwise.
export const useTaskPanelDocked = createSharedComposable(() => {
  const { width: windowWidth } = useWindowSize();
  const { visible: assistantVisible } = useAssistant();
  const canDock = computed(() => {
    if (windowWidth.value < MIN_DOCKED_WINDOW) return false;
    const assistant = assistantVisible.value ? MIN_ASSISTANT_WIDTH : 0;
    return windowWidth.value >= RAIL_WIDTH + assistant + MIN_CONTENT_WIDTH + TASK_PANEL_MIN_WIDTH;
  });
  const docked = computed(() => !!target.value && canDock.value);
  return { canDock, docked };
});

export const useTaskPanelWidth = createSharedComposable(() => {
  const saved = useLocalStorage("bureaucat:task-panel-width", 0);
  const { width: windowWidth } = useWindowSize();
  const { visible: assistantVisible } = useAssistant();
  const { width: assistantWidth } = useAssistantWidth();

  const defaultWidth = computed(() => (windowWidth.value >= 1280 ? 576 : 448));
  const max = computed(() => {
    const assistant = assistantVisible.value ? assistantWidth.value : 0;
    return Math.max(TASK_PANEL_MIN_WIDTH, windowWidth.value - RAIL_WIDTH - assistant - MIN_CONTENT_WIDTH);
  });
  const clamp = (value: number) => Math.round(Math.min(max.value, Math.max(TASK_PANEL_MIN_WIDTH, value)));

  const width = computed(() => clamp(saved.value || defaultWidth.value));

  function setWidth(value: number) {
    saved.value = clamp(value);
  }

  function resetWidth() {
    saved.value = 0;
  }

  return { width, min: TASK_PANEL_MIN_WIDTH, max, setWidth, resetWidth };
});
