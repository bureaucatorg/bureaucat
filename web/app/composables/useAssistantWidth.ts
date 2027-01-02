import { createSharedComposable, useLocalStorage, useWindowSize } from "@vueuse/core";

const MIN_WIDTH = 320;
const RAIL_WIDTH = 48;
const MIN_CONTENT_WIDTH = 320;

// Docked assistant width in px, for md screens and up; 0 in storage means the default.
export const useAssistantWidth = createSharedComposable(() => {
  const saved = useLocalStorage("bureaucat:assistant-width", 0);
  const { width: windowWidth } = useWindowSize();
  const { docked: taskPanelDocked } = useTaskPanelDocked();

  const defaultWidth = computed(() => (windowWidth.value >= 1024 ? 576 : 448));
  const max = computed(() => {
    const room = windowWidth.value - RAIL_WIDTH - MIN_CONTENT_WIDTH;
    // A docked task panel takes its minimum from the assistant; the saved width comes back on close.
    if (taskPanelDocked.value) return Math.max(MIN_WIDTH, room - TASK_PANEL_MIN_WIDTH);
    return Math.max(defaultWidth.value, room);
  });
  const clamp = (value: number) => Math.round(Math.min(max.value, Math.max(MIN_WIDTH, value)));

  const width = computed(() => clamp(saved.value || defaultWidth.value));

  function setWidth(value: number) {
    saved.value = clamp(value);
  }

  function resetWidth() {
    saved.value = 0;
  }

  return { width, min: MIN_WIDTH, max, setWidth, resetWidth };
});
