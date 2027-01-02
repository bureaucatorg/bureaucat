import { createSharedComposable, useLocalStorage, useWindowSize } from "@vueuse/core";

const RAIL_WIDTH = 48;
const MIN_CONTENT_WIDTH = 320;
const MIN_DOCKED_WINDOW = 768;
const MIN_ASSISTANT_WIDTH = 320;
export const TASK_PANEL_MIN_WIDTH = 360;

const revision = ref(0);

// The open task lives in the URL as ?task=KEY-NUM, so reloads, links and back/forward all follow it.
export function useTaskPanel() {
  const router = useRouter();

  const openId = computed(() => {
    const id = router.currentRoute.value.query.task;
    return typeof id === "string" ? id.toUpperCase() : "";
  });
  const target = computed(() => {
    const match = openId.value.match(/^(.+)-(\d+)$/);
    return match ? { projectKey: match[1]!, taskNumber: Number(match[2]) } : null;
  });

  function setTask(task: string | undefined, replace: boolean) {
    const { query, hash } = router.currentRoute.value;
    const to = { query: { ...query, task }, hash };
    return replace ? router.replace(to) : router.push(to);
  }

  async function openTask(projectKey: string, taskNumber: number, { replace = false } = {}) {
    if (!isTaskOpen(projectKey, taskNumber)) await setTask(`${projectKey.toUpperCase()}-${taskNumber}`, replace);
  }

  async function closeTask({ replace = false } = {}) {
    if (openId.value) await setTask(undefined, replace);
  }

  // For edits made on the page, so an open panel doesn't show old values.
  function refreshTask() {
    revision.value++;
  }

  function isTaskOpen(projectKey: string, taskNumber: number) {
    return openId.value === `${projectKey.toUpperCase()}-${taskNumber}`;
  }

  return { target, revision, openTask, closeTask, refreshTask, isTaskOpen };
}

// The panel docks beside the page when there is room, and covers it otherwise.
export const useTaskPanelDocked = createSharedComposable(() => {
  const { width: windowWidth } = useWindowSize();
  const { visible: assistantVisible } = useAssistant();
  const { target } = useTaskPanel();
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

  // 736 fits the task page's two-column layout.
  const defaultWidth = computed(() => (windowWidth.value >= 1280 ? 736 : 448));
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
