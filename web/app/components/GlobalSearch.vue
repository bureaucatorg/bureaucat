<script setup lang="ts">
import { Search, ListTodo, Calendar, FolderKanban, CornerDownLeft, Loader2, FileText, Shapes, ArrowRight } from "lucide-vue-next";
import type {
  SearchTaskResult,
  SearchPageResult,
  SearchCycleResult,
  SearchProjectResult,
} from "~/composables/useSearch";
import { taskHitHref, hasBodySnippet } from "~/types";

const open = defineModel<boolean>("open", { default: false });

const { query, results, loading, search, reset } = useSearch();

type FlatItem =
  | { type: "task"; data: SearchTaskResult }
  | { type: "page"; data: SearchPageResult }
  | { type: "cycle"; data: SearchCycleResult }
  | { type: "project"; data: SearchProjectResult }
  | { type: "all" };

const isExactProject = (p: SearchProjectResult) => {
  const q = query.value.trim().toLowerCase();
  return p.project_key.toLowerCase() === q || p.name.trim().toLowerCase() === q;
};
const projects = computed(() => {
  const list = results.value.projects;
  return [...list.filter(isExactProject), ...list.filter((p) => !isExactProject(p))];
});
const projectsFirst = computed(() => projects.value.length > 0 && isExactProject(projects.value[0]!));

const flatItems = computed<FlatItem[]>(() => {
  const projectItems = projects.value.map((p) => ({ type: "project" as const, data: p }));
  const items: FlatItem[] = [
    ...(projectsFirst.value ? projectItems : []),
    ...results.value.tasks.map((t) => ({ type: "task" as const, data: t })),
    ...results.value.pages.map((p) => ({ type: "page" as const, data: p })),
    ...results.value.cycles.map((c) => ({ type: "cycle" as const, data: c })),
    ...(projectsFirst.value ? [] : projectItems),
  ];
  if (query.value.trim()) items.push({ type: "all" });
  return items;
});

const activeIndex = ref(0);
const inputRef = ref<HTMLInputElement | null>(null);
const listRef = ref<HTMLElement | null>(null);

function onInput(e: Event) {
  const value = (e.target as HTMLInputElement).value;
  search(value);
  activeIndex.value = 0;
}

watch(flatItems, () => {
  if (activeIndex.value >= flatItems.value.length) {
    activeIndex.value = Math.max(0, flatItems.value.length - 1);
  }
});

function hrefFor(item: FlatItem): string {
  if (item.type === "all") {
    return `/search?q=${encodeURIComponent(query.value.trim())}`;
  }
  if (item.type === "task") {
    return taskHitHref(item.data);
  }
  if (item.type === "page") {
    return `/projects/${item.data.project_key}/pages/${item.data.page_number}`;
  }
  if (item.type === "cycle") {
    return `/projects/${item.data.project_key}/cycles/${item.data.id}`;
  }
  return `/projects/${item.data.project_key}`;
}

function selectItem(item: FlatItem) {
  navigateTo(hrefFor(item));
  open.value = false;
}

function onKeydown(e: KeyboardEvent) {
  if (!open.value) return;
  if (e.key === "ArrowDown") {
    e.preventDefault();
    if (flatItems.value.length === 0) return;
    activeIndex.value = (activeIndex.value + 1) % flatItems.value.length;
    scrollActiveIntoView();
  } else if (e.key === "ArrowUp") {
    e.preventDefault();
    if (flatItems.value.length === 0) return;
    activeIndex.value =
      (activeIndex.value - 1 + flatItems.value.length) % flatItems.value.length;
    scrollActiveIntoView();
  } else if (e.key === "Enter") {
    const item = flatItems.value[activeIndex.value];
    if (item) {
      e.preventDefault();
      selectItem(item);
    }
  }
}

function scrollActiveIntoView() {
  nextTick(() => {
    const el = listRef.value?.querySelector<HTMLElement>(
      `[data-index="${activeIndex.value}"]`,
    );
    el?.scrollIntoView({ block: "nearest" });
  });
}

// Ctrl+K / Cmd+K to open globally
function onGlobalKeydown(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && (e.key === "k" || e.key === "K")) {
    e.preventDefault();
    open.value = !open.value;
  }
}

onMounted(() => {
  window.addEventListener("keydown", onGlobalKeydown);
});

onBeforeUnmount(() => {
  window.removeEventListener("keydown", onGlobalKeydown);
});

watch(open, (isOpen) => {
  if (isOpen) {
    activeIndex.value = 0;
    nextTick(() => inputRef.value?.focus());
  } else {
    reset();
  }
});

const hasResults = computed(() => flatItems.value.some((item) => item.type !== "all"));
const showEmpty = computed(
  () => !loading.value && query.value.trim().length > 0 && !hasResults.value,
);
const showIdle = computed(() => query.value.trim().length === 0);

// Index offsets so rows can compute their flat index for activeIndex comparison
const leadingProjects = computed(() => (projectsFirst.value ? projects.value.length : 0));
const taskOffset = computed(() => leadingProjects.value);
const pageOffset = computed(() => taskOffset.value + results.value.tasks.length);
const cycleOffset = computed(() => pageOffset.value + results.value.pages.length);
const projectOffset = computed(() =>
  projectsFirst.value ? 0 : cycleOffset.value + results.value.cycles.length,
);
const allIndex = computed(() => flatItems.value.length - 1);

const isMac = computed(() => {
  if (typeof navigator === "undefined") return false;
  return /Mac|iPhone|iPad/.test(navigator.platform);
});
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent
      :show-close-button="false"
      class="top-[12%] translate-y-0 sm:max-w-xl p-0 gap-0 overflow-hidden border-border/60"
      @keydown="onKeydown"
    >
      <!-- visually-hidden title/description for a11y (DialogContent requires them) -->
      <DialogTitle class="sr-only">Global search</DialogTitle>
      <DialogDescription class="sr-only">
        Search across tasks, comments, pages, cycles, and projects you have access to.
      </DialogDescription>

      <div class="flex items-center gap-3 border-b border-border/60 px-4 py-3">
        <Search class="size-4 text-muted-foreground shrink-0" />
        <input
          ref="inputRef"
          :value="query"
          type="text"
          placeholder="Search tasks, comments, pages… try assignee:me"
          autocomplete="off"
          spellcheck="false"
          class="w-full bg-transparent text-[15px] placeholder:text-muted-foreground focus:outline-none"
          @input="onInput"
        />
        <Loader2 v-if="loading" class="size-4 animate-spin text-muted-foreground" />
        <kbd
          class="hidden sm:inline-flex h-5 select-none items-center gap-1 rounded border border-border/60 bg-muted/40 px-1.5 font-mono text-[10px] font-medium text-muted-foreground"
        >
          esc
        </kbd>
      </div>

      <div
        ref="listRef"
        class="max-h-[min(440px,60vh)] overflow-y-auto py-1"
      >
        <div v-if="showIdle" class="px-4 py-10 text-center text-sm text-muted-foreground">
          <p>Start typing to search across everything you can access.</p>
          <div class="mt-6 flex justify-center">
            <table class="border-separate border-spacing-x-6 border-spacing-y-2 text-left">
              <tbody>
                <tr>
                  <td class="align-middle">
                    <span class="flex items-center gap-1">
                      <kbd
                        class="inline-flex h-4 items-center rounded border border-border/60 bg-background px-1 font-mono text-[10px]"
                      >
                        {{ isMac ? "⌘" : "Ctrl" }}
                      </kbd>
                      <kbd
                        class="inline-flex h-4 min-w-4 items-center justify-center rounded border border-border/60 bg-background px-1 font-mono text-[10px]"
                        >K</kbd
                      >
                    </span>
                  </td>
                  <td class="align-middle text-[11px] leading-none text-muted-foreground">Search</td>
                </tr>
                <tr>
                  <td class="align-middle">
                    <span class="flex items-center gap-1">
                      <kbd
                        class="inline-flex h-4 items-center rounded border border-border/60 bg-background px-1 font-mono text-[10px]"
                        >Shift</kbd
                      >
                      <kbd
                        class="inline-flex h-4 min-w-4 items-center justify-center rounded border border-border/60 bg-background px-1 font-mono text-[10px]"
                        >C</kbd
                      >
                    </span>
                  </td>
                  <td class="align-middle text-[11px] leading-none text-muted-foreground">Create task</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <template v-else>
          <div v-if="showEmpty" class="px-4 pt-8 pb-4 text-center text-sm text-muted-foreground">
            No quick matches for <span class="text-foreground">"{{ query }}"</span>.
          </div>

          <div class="flex flex-col">
          <!-- Tasks -->
          <div v-if="results.tasks.length" class="mb-1">
            <div
              class="px-4 pt-2 pb-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted-foreground/80"
            >
              Tasks
            </div>
            <button
              v-for="(task, i) in results.tasks"
              :key="task.id"
              type="button"
              :data-index="taskOffset + i"
              class="w-full flex items-center gap-3 px-4 py-2 text-left transition-colors"
              :class="
                activeIndex === taskOffset + i
                  ? 'bg-accent/70'
                  : 'hover:bg-accent/40'
              "
              @click="selectItem({ type: 'task', data: task })"
              @mouseenter="activeIndex = taskOffset + i"
            >
              <ListTodo class="size-4 shrink-0 text-muted-foreground" />
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <span
                    class="font-mono text-[11px] text-muted-foreground shrink-0 tabular-nums"
                  >
                    {{ task.task_key }}
                  </span>
                  <span class="truncate text-sm"><SearchHighlight :parts="task.match?.title" :text="task.title" /></span>
                </div>
                <SearchSnippet
                  v-if="hasBodySnippet(task.match)"
                  class="mt-0.5"
                  :parts="task.match.snippet"
                  :source="task.match.source"
                  :author="task.match.comment_author"
                />
              </div>
              <div
                class="shrink-0 hidden sm:flex items-center gap-1.5 text-[11px] text-muted-foreground"
              >
                <span
                  class="inline-block size-1.5 rounded-full"
                  :style="{ backgroundColor: schemeColor(task.state_color) }"
                />
                <span>{{ task.state_name }}</span>
              </div>
            </button>
          </div>

          <!-- Pages -->
          <div v-if="results.pages.length" class="mb-1">
            <div
              class="px-4 pt-2 pb-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted-foreground/80"
            >
              Pages
            </div>
            <button
              v-for="(page, i) in results.pages"
              :key="page.id"
              type="button"
              :data-index="pageOffset + i"
              class="w-full flex items-center gap-3 px-4 py-2 text-left transition-colors"
              :class="
                activeIndex === pageOffset + i
                  ? 'bg-accent/70'
                  : 'hover:bg-accent/40'
              "
              @click="selectItem({ type: 'page', data: page })"
              @mouseenter="activeIndex = pageOffset + i"
            >
              <component :is="page.kind === 'canvas' ? Shapes : FileText" class="size-4 shrink-0 text-muted-foreground" />
              <div class="min-w-0 flex-1">
                <span class="block truncate text-sm"><SearchHighlight :parts="page.title_highlight" :text="page.title" /></span>
                <SearchSnippet v-if="page.snippet?.length" class="mt-0.5" :parts="page.snippet" />
              </div>
              <span class="shrink-0 hidden sm:inline font-mono text-[11px] text-muted-foreground">
                {{ page.project_key }}
              </span>
            </button>
          </div>

          <!-- Cycles -->
          <div v-if="results.cycles.length" class="mb-1">
            <div
              class="px-4 pt-2 pb-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted-foreground/80"
            >
              Cycles
            </div>
            <button
              v-for="(cycle, i) in results.cycles"
              :key="cycle.id"
              type="button"
              :data-index="cycleOffset + i"
              class="w-full flex items-center gap-3 px-4 py-2 text-left transition-colors"
              :class="
                activeIndex === cycleOffset + i
                  ? 'bg-accent/70'
                  : 'hover:bg-accent/40'
              "
              @click="selectItem({ type: 'cycle', data: cycle })"
              @mouseenter="activeIndex = cycleOffset + i"
            >
              <Calendar class="size-4 shrink-0 text-muted-foreground" />
              <div class="min-w-0 flex-1">
                <span class="truncate text-sm">{{ cycle.title }}</span>
              </div>
              <div
                class="shrink-0 hidden sm:flex items-center gap-1.5 text-[11px] text-muted-foreground"
              >
                <span class="font-mono">{{ cycle.project_key }}</span>
                <span class="text-muted-foreground/60">·</span>
                <span>{{ cycle.start_date }} → {{ cycle.end_date }}</span>
              </div>
            </button>
          </div>

          <!-- Projects -->
          <div v-if="projects.length" class="mb-1" :class="{ 'order-first': projectsFirst }">
            <div
              class="px-4 pt-2 pb-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted-foreground/80"
            >
              Projects
            </div>
            <button
              v-for="(project, i) in projects"
              :key="project.id"
              type="button"
              :data-index="projectOffset + i"
              class="w-full flex items-center gap-3 px-4 py-2 text-left transition-colors"
              :class="
                activeIndex === projectOffset + i
                  ? 'bg-accent/70'
                  : 'hover:bg-accent/40'
              "
              @click="selectItem({ type: 'project', data: project })"
              @mouseenter="activeIndex = projectOffset + i"
            >
              <img
                v-if="project.icon_url"
                :src="project.icon_url"
                :alt="project.name"
                class="size-4 shrink-0 rounded object-cover"
              />
              <FolderKanban v-else class="size-4 shrink-0 text-muted-foreground" />
              <div class="min-w-0 flex-1 flex items-center gap-2">
                <span
                  class="font-mono text-[11px] text-muted-foreground shrink-0"
                >
                  {{ project.project_key }}
                </span>
                <span class="truncate text-sm">{{ project.name }}</span>
              </div>
              <div
                v-if="project.description"
                class="shrink-0 hidden md:block max-w-[16rem] truncate text-[11px] text-muted-foreground"
              >
                {{ project.description }}
              </div>
            </button>
          </div>

          </div>

          <button
            type="button"
            :data-index="allIndex"
            class="w-full flex items-center gap-3 border-t border-border/40 px-4 py-2.5 text-left text-sm transition-colors"
            :class="activeIndex === allIndex ? 'bg-accent/70' : 'hover:bg-accent/40'"
            @click="selectItem({ type: 'all' })"
            @mouseenter="activeIndex = allIndex"
          >
            <Search class="size-4 shrink-0 text-muted-foreground" />
            <span class="min-w-0 flex-1 truncate">
              See all results for <span class="font-medium">"{{ query.trim() }}"</span>
            </span>
            <ArrowRight class="size-4 shrink-0 text-muted-foreground" />
          </button>
        </template>
      </div>

      <div
        class="flex items-center justify-between border-t border-border/60 bg-muted/20 px-4 py-2 text-[11px] text-muted-foreground"
      >
        <div class="flex items-center gap-3">
          <span class="flex items-center gap-1">
            <kbd
              class="inline-flex h-4 min-w-4 items-center justify-center rounded border border-border/60 bg-background px-1 font-mono text-[10px]"
              >↑</kbd
            >
            <kbd
              class="inline-flex h-4 min-w-4 items-center justify-center rounded border border-border/60 bg-background px-1 font-mono text-[10px]"
              >↓</kbd
            >
            navigate
          </span>
          <span class="flex items-center gap-1">
            <kbd
              class="inline-flex h-4 min-w-4 items-center justify-center rounded border border-border/60 bg-background px-1 font-mono text-[10px]"
            >
              <CornerDownLeft class="size-2.5" />
            </kbd>
            open
          </span>
        </div>
        <span class="flex items-center gap-1">
          <kbd
            class="inline-flex h-4 items-center rounded border border-border/60 bg-background px-1 font-mono text-[10px]"
          >
            {{ isMac ? "⌘" : "Ctrl" }}
          </kbd>
          <kbd
            class="inline-flex h-4 min-w-4 items-center justify-center rounded border border-border/60 bg-background px-1 font-mono text-[10px]"
            >K</kbd
          >
          to toggle
        </span>
      </div>
    </DialogContent>
  </Dialog>
</template>
