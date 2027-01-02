<script setup lang="ts">
import {
  ListTodo,
  Kanban,
  FileText,
  Repeat,
  Layers,
  Users,
  Settings,
  Plus,
  Loader2,
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  Eye,
  Save,
  FolderInput,
  Download,
  X,
  Lock,
  Trash2,
  BarChart3,
  Workflow as WorkflowIcon,
} from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { FilterTree, ProjectView, MoveTasksResponse, Task } from "~/types";
import { PRIORITY_LABELS } from "~/types";

definePageMeta({
  middleware: ["auth"],
});

const route = useRoute();
const router = useRouter();
const projectKey = computed(() => route.params.key as string);

// Valid tab values
const validTabs = ["tasks", "board", "pages", "cycles", "modules", "views", "members", "stats", "workflow", "settings"] as const;
type TabValue = (typeof validTabs)[number];
const adminTabs = ["workflow", "settings"];
const settingsSections = [
  { id: "settings-general", label: "General" },
  { id: "settings-tasks", label: "Tasks" },
  { id: "settings-integrations", label: "Integrations" },
  { id: "settings-danger", label: "Danger zone" },
] as const;

const activeTab = computed({
  get: () => {
    const tab = route.query.tab as string;
    if (!validTabs.includes(tab as TabValue)) return "tasks";
    return adminTabs.includes(tab) && !isAdmin.value ? "tasks" : tab;
  },
  set: (value: string) => {
    router.replace({
      query: { ...route.query, tab: value === "tasks" ? undefined : value },
    });
  },
});

const {
  currentProject,
  members,
  states,
  labels,
  templates,
  getProject,
  listMembers,
  listStates,
  listLabels,
  listTemplates,
} = useProjects();

useHead({
  title: computed(() => currentProject.value?.name ?? projectKey.value),
});

// Keep the sidebar switcher on the workspace of the project being viewed.
const { workspaces: allWorkspaces, currentWorkspace, setCurrentWorkspace } = useWorkspaces();
watch(
  [() => currentProject.value?.workspace_id, allWorkspaces],
  ([wsId]) => {
    if (!wsId || currentWorkspace.value?.id === wsId) return;
    const ws = allWorkspaces.value.find((w) => w.id === wsId);
    if (ws) setCurrentWorkspace(ws);
  },
  { immediate: true }
);

const {
  tasks,
  loading: tasksLoading,
  total: totalTasks,
  page: tasksPage,
  totalPages: tasksTotalPages,
  listTasks,
  fetchAllTasks,
  deleteTasks,
} = useTasks();

const { user } = useAuth();
const currentUserId = computed(() => user.value?.id);

const {
  views,
  listViews,
  getView,
} = useViews();

const {
  tree,
  setTree,
  clearTreeAndView,
  clearAll,
  sortBy,
  sortDir,
  groupBy,
  activeViewSlug,
  setActiveView,
  searchQuery,
  effectiveTree,
  hydrateFromUrl,
  encodeTree,
} = useFilterTree();

const loading = ref(true);
const error = ref<string | null>(null);
const isMissing = computed(() => /not found/i.test(error.value || ""));

// Tasks-per-page selection, persisted locally so it survives refreshes.
const PER_PAGE_OPTIONS = [20, 50, 100] as const;
const PER_PAGE_STORAGE_KEY = "bureaucat:tasksPerPage";
const perPage = ref(20);

onMounted(() => {
  const stored = parseInt(localStorage.getItem(PER_PAGE_STORAGE_KEY) ?? "", 10);
  if (PER_PAGE_OPTIONS.includes(stored as (typeof PER_PAGE_OPTIONS)[number])) {
    perPage.value = stored;
  }
});

function handlePerPageChange(value: unknown) {
  const next = parseInt(String(value), 10);
  if (!PER_PAGE_OPTIONS.includes(next as (typeof PER_PAGE_OPTIONS)[number])) return;
  perPage.value = next;
  localStorage.setItem(PER_PAGE_STORAGE_KEY, String(next));
  clearSelection();
  setPageInUrl(1);
  loadTasks(1);
}

const showCreateTask = ref(false);
const showAddMember = ref(false);
const showSaveView = ref(false);
const renameViewTarget = ref<ProjectView | null>(null);

const isAdmin = computed(() => currentProject.value?.role === "admin");
const isMember = computed(
  () => currentProject.value?.role === "admin" || currentProject.value?.role === "member"
);
const isDisabled = computed(() => currentProject.value?.disabled ?? false);
// A member can mutate the project only while it is enabled.
const canWrite = computed(() => isMember.value && !isDisabled.value);

// Bulk task selection / move.
const selectedTasks = ref<Set<number>>(new Set());
const showBulkMove = ref(false);
const showBulkDelete = ref(false);
const bulkDeleting = ref(false);

function toggleTaskSelection(taskNumber: number) {
  if (selectedTasks.value.has(taskNumber)) selectedTasks.value.delete(taskNumber);
  else selectedTasks.value.add(taskNumber);
  selectedTasks.value = new Set(selectedTasks.value);
}

function clearSelection() {
  selectedTasks.value = new Set();
}

// True when every task on the current page is selected.
const allSelected = computed(
  () => tasks.value.length > 0 && tasks.value.every((t) => selectedTasks.value.has(t.task_number))
);

function toggleSelectAll() {
  if (allSelected.value) {
    selectedTasks.value = new Set();
  } else {
    selectedTasks.value = new Set(tasks.value.map((t) => t.task_number));
  }
}

async function handleBulkMoved(payload: { targetKey: string; result?: MoveTasksResponse }) {
  const result = payload.result;
  if (result) {
    if (result.failed > 0) {
      toast.warning(`Moved ${result.moved} task${result.moved === 1 ? "" : "s"}, ${result.failed} failed`);
    } else {
      toast.success(`Moved ${result.moved} task${result.moved === 1 ? "" : "s"}`);
    }
  }
  selectedTasks.value = new Set();
  await loadTasks(tasksPage.value);
}

async function handleBulkDelete() {
  bulkDeleting.value = true;
  const result = await deleteTasks(projectKey.value, Array.from(selectedTasks.value));
  bulkDeleting.value = false;

  if (!result.success) {
    toast.error(result.error || "Failed to delete tasks");
    return;
  }

  const data = result.data;
  if (data && data.failed > 0) {
    toast.warning(`Deleted ${data.deleted} task${data.deleted === 1 ? "" : "s"}, ${data.failed} failed`);
  } else {
    toast.success(`Deleted ${data?.deleted ?? 0} task${data?.deleted === 1 ? "" : "s"}`);
  }

  showBulkDelete.value = false;
  selectedTasks.value = new Set();
  await loadTasks(tasksPage.value);
}

// ---- CSV export of the tasks matching the current filters ----
const exporting = ref(false);

function csvCell(value: unknown): string {
  const s = value == null ? "" : String(value);
  // Quote when the cell contains a delimiter, quote, or newline; escape quotes.
  return /[",\n\r]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}

async function exportTasks() {
  if (exporting.value) return;
  exporting.value = true;
  try {
    const hasFilter = effectiveTree.value.children.length > 0;
    const result = await fetchAllTasks(projectKey.value, {
      tree: effectiveTree.value,
      sortBy: sortBy.value,
      sortDir: sortDir.value,
      viewSlug: hasFilter ? activeViewSlug.value ?? undefined : undefined,
    });

    if (!result.success || !result.data) {
      toast.error(result.error || "Failed to export tasks");
      return;
    }

    const rows = result.data;
    if (rows.length === 0) {
      toast.info("No tasks to export");
      return;
    }

    const headers = [
      "Task ID",
      "Title",
      "State",
      "Priority",
      "Estimate",
      "Assignees",
      "Labels",
      "Start Date",
      "Due Date",
      "Created By",
      "Created At",
      "Updated At",
      "Comments",
      "Parent",
    ];

    const lines = [headers.map(csvCell).join(",")];
    for (const t of rows) {
      const assignees = (t.assignees ?? [])
        .map((a) => `${a.first_name} ${a.last_name}`.trim() || a.username)
        .join("; ");
      const labels = (t.labels ?? []).map((l) => l.name).join("; ");
      const priority = PRIORITY_LABELS[t.priority]?.label ?? String(t.priority);
      const creator = `${t.creator_first_name} ${t.creator_last_name}`.trim() || t.creator_username;
      const parent = t.parent_project_key
        ? `${t.parent_project_key}-${t.parent_task_number} ${t.parent_task_title ?? ""}`.trim()
        : "";
      lines.push(
        [
          t.task_id,
          t.title,
          t.state_name,
          priority,
          t.estimate ?? "",
          assignees,
          labels,
          t.start_date ?? "",
          t.due_date ?? "",
          creator,
          t.created_at,
          t.updated_at,
          t.comment_count,
          parent,
        ]
          .map(csvCell)
          .join(",")
      );
    }

    // Prepend a BOM so Excel opens UTF-8 correctly.
    const blob = new Blob(["﻿" + lines.join("\r\n")], {
      type: "text/csv;charset=utf-8;",
    });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `${projectKey.value}-tasks.csv`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);

    toast.success(`Exported ${rows.length} task${rows.length === 1 ? "" : "s"}`);
  } finally {
    exporting.value = false;
  }
}

const currentPageFromUrl = computed(() => {
  const p = parseInt(route.query.page as string, 10);
  return Number.isFinite(p) && p > 0 ? p : 1;
});

function setPageInUrl(page: number) {
  router.replace({
    query: { ...route.query, page: page > 1 ? String(page) : undefined },
  });
}

async function loadProject() {
  loading.value = true;
  error.value = null;

  const result = await getProject(projectKey.value);
  if (!result.success) {
    error.value = result.error || "Failed to load project";
    loading.value = false;
    return;
  }

  await Promise.all([
    listMembers(projectKey.value),
    listStates(projectKey.value),
    listLabels(projectKey.value),
    listTemplates(projectKey.value),
    listViews(projectKey.value),
  ]);

  // If the URL referenced a saved view but carried no ?f=, hydrate the filters
  // from the stored view so the chip row and group-by match what's running.
  if (activeViewSlug.value && tree.value.children.length === 0) {
    const res = await getView(projectKey.value, activeViewSlug.value);
    if (res.success && res.data) {
      setTree(res.data.filter_tree);
      sortBy.value = res.data.sort_by;
      sortDir.value = res.data.sort_dir;
      groupBy.value = res.data.group_by;
    } else {
      // View disappeared or became inaccessible — drop the stale slug.
      setActiveView(null);
    }
  }

  await reloadActiveTasks();
  loading.value = false;
}

// Refetches in place so open tabs (and their unsaved edits) stay mounted.
async function refreshProject() {
  if (loading.value || error.value) return;
  const result = await getProject(projectKey.value);
  if (!result.success) return;
  await Promise.all([
    listMembers(projectKey.value),
    listStates(projectKey.value),
    listLabels(projectKey.value),
    listTemplates(projectKey.value),
    listViews(projectKey.value),
    reloadActiveTasks(),
  ]);
}

onDataChanged(refreshProject);

const BOARD_CLOSED_LIMIT = 100;
const BOARD_CLOSED_DAYS = 14;
const CLOSED_STATE_TYPES = ["completed", "cancelled"];

const boardTasks = ref<Task[]>([]);
let boardRequestId = 0;

const isDefaultScope = computed(
  () => !searchQuery.value && tree.value.children.length === 0 && !activeViewSlug.value
);

const filterHint = computed(() => {
  if (!isDefaultScope.value || activeTab.value === "board") return undefined;
  return "Hiding completed and cancelled tasks";
});

function closedSinceDate(): string {
  // "after" is exclusive of the given day, so step back one extra day.
  const d = new Date(Date.now() - (BOARD_CLOSED_DAYS + 1) * 24 * 60 * 60 * 1000);
  return d.toISOString().slice(0, 10);
}

async function loadBoardTasks() {
  const requestId = ++boardRequestId;
  const sort = { sortBy: sortBy.value, sortDir: sortDir.value };
  let next: Task[];

  if (isDefaultScope.value) {
    const [open, closed] = await Promise.all([
      fetchAllTasks(projectKey.value, {
        ...sort,
        tree: {
          children: [{ predicate: { field: "state_type", op: "not_in", value: CLOSED_STATE_TYPES } }],
        },
      }),
      fetchAllTasks(
        projectKey.value,
        {
          sortBy: "updated_at",
          sortDir: "desc",
          tree: {
            children: [
              { predicate: { field: "state_type", op: "in", value: CLOSED_STATE_TYPES } },
              { predicate: { field: "updated_at", op: "after", value: closedSinceDate() } },
            ],
          },
        },
        BOARD_CLOSED_LIMIT
      ),
    ]);
    next = [...(open.data ?? []), ...(closed.data ?? [])];
  } else {
    const hasFilter = effectiveTree.value.children.length > 0;
    const res = await fetchAllTasks(projectKey.value, {
      ...sort,
      tree: effectiveTree.value,
      viewSlug: hasFilter ? activeViewSlug.value ?? undefined : undefined,
    });
    next = res.data ?? [];
  }

  if (requestId === boardRequestId) boardTasks.value = next;
}

function reloadActiveTasks() {
  return activeTab.value === "board"
    ? loadBoardTasks()
    : loadTasks(currentPageFromUrl.value);
}

async function loadTasks(page = 1) {
  // The server falls back to a saved view's filter (?view=) only when no
  // explicit tree (?f=) is sent. If the user has emptied the filter — e.g. by
  // removing the last chip — we must NOT pass the view slug, or the server
  // would re-hydrate the view's filter and the "clear" would appear to do
  // nothing. Only hand over the slug while an actual filter is present.
  const hasFilter = effectiveTree.value.children.length > 0;
  await listTasks(projectKey.value, page, perPage.value, {
    tree: effectiveTree.value,
    sortBy: sortBy.value,
    sortDir: sortDir.value,
    viewSlug: hasFilter ? activeViewSlug.value ?? undefined : undefined,
  });
}

async function handleTaskCreated() {
  if (activeTab.value === "board") {
    await loadBoardTasks();
    return;
  }
  setPageInUrl(1);
  await loadTasks(1);
}

async function handleMemberAdded() {
  await listMembers(projectKey.value);
}

async function handleSettingsRefresh() {
  await Promise.all([
    getProject(projectKey.value),
    listStates(projectKey.value),
    listLabels(projectKey.value),
    listTemplates(projectKey.value),
  ]);
}

function prevPage() {
  if (tasksPage.value > 1) {
    clearSelection();
    setPageInUrl(tasksPage.value - 1);
  }
}
function nextPage() {
  if (tasksPage.value < tasksTotalPages.value) {
    clearSelection();
    setPageInUrl(tasksPage.value + 1);
  }
}

async function applyView(slug: string) {
  const res = await getView(projectKey.value, slug);
  if (!res.success || !res.data) return;
  const v: ProjectView = res.data;

  // Build all query params in one go to avoid race conditions from
  // multiple router.replace() calls overwriting each other.
  const q: Record<string, string | undefined> = { ...route.query };

  // View slug
  q.view = v.slug;

  // Filter tree
  if (v.filter_tree && v.filter_tree.children.length > 0) {
    q.f = encodeTree(v.filter_tree);
  } else {
    delete q.f;
  }

  // Sort
  q.sort_by = v.sort_by === "created_at" ? undefined : v.sort_by;
  q.sort_dir = v.sort_dir === "desc" ? undefined : v.sort_dir;

  // Group by
  q.group_by = v.group_by === "state" ? undefined : v.group_by;

  // Switch to the view's default tab
  const targetTab = v.default_tab || "tasks";
  q.tab = targetTab === "tasks" ? undefined : targetTab;

  // Reset page
  delete q.page;

  await router.replace({ query: q });

  // Sync local tree state after the route has updated
  setTree(v.filter_tree, { resetPage: false });
}

function openRenameView(view: ProjectView) {
  renameViewTarget.value = view;
  showSaveView.value = true;
}

function resetFilters() {
  clearAll();
}

function handleTreeUpdate(next: FilterTree) {
  // Removing the last chip means "no filter" — also drop the saved-view slug so
  // the server doesn't fall back to the view's filter (and it doesn't return on
  // the next visit). Any remaining chips keep the view association (drift).
  if (next.children.length === 0) {
    clearTreeAndView();
    return;
  }
  setTree(next);
}

// React to URL page changes (including browser back/forward)
watch(currentPageFromUrl, (newPage) => {
  if (!loading.value && newPage !== tasksPage.value) {
    loadTasks(newPage);
  }
});

// Reload tasks when effective filter, sort, or active view changes.
// Page reset is handled by the individual URL writers (setTree, searchQuery,
// sortBy/sortDir) in a single router.replace each — issuing another replace
// here would race and clobber the just-written ?f= (dropping the filter from
// the URL, so it would vanish on browser back).
watch(
  [effectiveTree, sortBy, sortDir, activeViewSlug],
  () => {
    if (loading.value) return;
    if (activeTab.value === "board") loadBoardTasks();
    else loadTasks(1);
  },
  { deep: true }
);

watch(activeTab, (tab, prev) => {
  if (loading.value) return;
  if (tab === "board" || (tab === "tasks" && prev === "board")) reloadActiveTasks();
});

const existingMemberIds = computed(() => members.value.map((m) => m.user_id));

onMounted(async () => {
  await hydrateFromUrl();
  loadProject();
});
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <Navbar />

    <main id="main-content" class="flex-1 overflow-x-clip">
      <div class="mx-auto max-w-6xl px-6 py-8">
        <div v-if="loading" class="flex items-center justify-center py-20">
          <Loader2 class="size-8 animate-spin text-muted-foreground" />
        </div>

        <NotFoundState
          v-else-if="error"
          :code="isMissing ? 404 : '!'"
          :title="isMissing ? 'Project not found' : 'Could not open this project'"
          :message="isMissing
            ? 'No project is registered under this key, or you no longer have access to it.'
            : error"
          :reference="projectKey"
          :stamp="isMissing ? 'NOT ON FILE' : 'RETURNED'"
        >
          <template #actions>
            <Button as-child>
              <NuxtLink to="/projects">All projects</NuxtLink>
            </Button>
            <Button variant="outline" @click="loadProject">Try again</Button>
          </template>
        </NotFoundState>

        <template v-else-if="currentProject">
          <ProjectHeader
            :project="currentProject"
            :member-count="members.length"
          />

          <div
            v-if="isDisabled"
            class="mt-4 flex items-center gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm text-amber-700 dark:text-amber-400"
          >
            <Lock class="size-4 shrink-0" />
            <span>
              This project is disabled and read-only. No changes can be made until an admin re-enables it in Settings.
            </span>
          </div>

          <Tabs v-model="activeTab" activation-mode="manual" class="mt-6">
            <div class="flex items-center justify-between gap-3">
              <TabsList class="min-w-0 max-w-full justify-start overflow-x-auto">
                <TabsTrigger value="tasks" class="gap-2">
                  <ListTodo class="size-4" />
                  Tasks
                </TabsTrigger>
                <TabsTrigger value="board" class="gap-2">
                  <Kanban class="size-4" />
                  Board
                </TabsTrigger>
                <TabsTrigger value="pages" class="gap-2">
                  <FileText class="size-4" />
                  Pages
                </TabsTrigger>
                <TabsTrigger value="cycles" class="gap-2">
                  <Repeat class="size-4" />
                  Cycles
                </TabsTrigger>
                <TabsTrigger value="modules" class="gap-2">
                  <Layers class="size-4" />
                  Modules
                </TabsTrigger>
                <TabsTrigger value="members" class="gap-2">
                  <Users class="size-4" />
                  Members
                </TabsTrigger>
                <TabsTrigger value="views" class="gap-2">
                  <Eye class="size-4" />
                  Views
                  <span
                    v-if="views.length > 0"
                    class="ml-0.5 rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
                  >
                    {{ views.length }}
                  </span>
                </TabsTrigger>
                <TabsTrigger value="stats" class="gap-2">
                  <BarChart3 class="size-4" />
                  Stats
                </TabsTrigger>
                <TabsTrigger v-if="isAdmin" value="workflow" class="gap-2">
                  <WorkflowIcon class="size-4" />
                  Workflow
                </TabsTrigger>
                <TabsTrigger v-if="isAdmin" value="settings" class="gap-2">
                  <Settings class="size-4" />
                  Settings
                </TabsTrigger>
              </TabsList>

              <Button
                v-if="activeTab === 'tasks' || activeTab === 'board'"
                variant="outline"
                size="sm"
                class="gap-1.5"
                @click="renameViewTarget = null; showSaveView = true"
              >
                <Save class="size-3.5" />
                {{ activeViewSlug ? "Save as view" : "Save view" }}
              </Button>
            </div>

            <!-- Shared filter bar for tasks + board tabs -->
            <div
              v-if="activeTab === 'tasks' || activeTab === 'board'"
              class="mt-6 space-y-3"
            >
              <div class="flex items-start gap-3">
                <FilterBar
                  class="flex-1"
                  :tree="tree"
                  :search-query="searchQuery"
                  :sort-by="sortBy"
                  :sort-dir="sortDir"
                  :group-by="groupBy"
                  :states="states"
                  :labels="labels"
                  :members="members"
                  :show-group-by="activeTab === 'board'"
                  :default-hint="filterHint"
                  @update:tree="handleTreeUpdate"
                  @update:search-query="(v) => (searchQuery = v)"
                  @update:sort-by="(v) => (sortBy = v)"
                  @update:sort-dir="(v) => (sortDir = v)"
                  @update:group-by="(v) => (groupBy = v)"
                  @reset="resetFilters"
                />
                <div v-if="canWrite" class="flex items-center">
                  <Button class="rounded-r-none" @click="showCreateTask = true">
                    <Plus class="mr-2 size-4" />
                    Create Task
                  </Button>
                  <Button
                    class="rounded-l-none border-l border-primary-foreground/20 px-2"
                    aria-label="Create task in full page"
                    as-child
                  >
                    <a :href="`/projects/${projectKey}/tasks/new`" target="_blank">
                      <ExternalLink class="size-4" />
                    </a>
                  </Button>
                </div>
              </div>
            </div>

            <!-- Tasks Tab -->
            <TabsContent value="tasks" class="mt-6 space-y-4">
              <div v-if="tasksLoading && tasks.length === 0" class="flex items-center justify-center py-12">
                <Loader2 class="size-6 animate-spin text-muted-foreground" />
              </div>

              <div
                v-else-if="tasks.length === 0"
                class="flex flex-col items-center justify-center rounded-lg border border-dashed py-16"
              >
                <ListTodo class="size-8 text-muted-foreground" />
                <h3 class="mt-4 font-semibold">No tasks match</h3>
                <p class="mt-1 text-sm text-muted-foreground">
                  Try clearing filters or create a new task.
                </p>
                <Button v-if="canWrite" class="mt-4" as-child>
                  <NuxtLink :to="`/projects/${projectKey}/tasks/new`">
                    <Plus class="mr-2 size-4" />
                    Create Task
                  </NuxtLink>
                </Button>
              </div>

              <template v-else>
                <div
                  class="flex items-center justify-between rounded-md border bg-muted/40 px-3 py-2"
                >
                  <div class="flex items-center gap-3">
                    <Button v-if="canWrite" variant="outline" size="sm" @click="toggleSelectAll">
                      {{ allSelected ? "Deselect all" : "Select all" }}
                    </Button>
                    <span v-if="selectedTasks.size > 0" class="text-sm font-medium">
                      {{ selectedTasks.size }} selected
                    </span>
                  </div>
                  <div class="flex items-center gap-2">
                    <template v-if="selectedTasks.size > 0">
                      <Button size="sm" @click="showBulkMove = true">
                        <FolderInput class="mr-2 size-4" />
                        Move
                      </Button>
                      <Button
                        v-if="isAdmin"
                        variant="destructive"
                        size="sm"
                        @click="showBulkDelete = true"
                      >
                        <Trash2 class="mr-2 size-4" />
                        Delete
                      </Button>
                      <Button variant="ghost" size="sm" @click="clearSelection">
                        <X class="mr-1 size-4" />
                        Clear
                      </Button>
                    </template>
                    <Button
                      variant="outline"
                      size="sm"
                      class="has-[>svg]:px-3"
                      :disabled="exporting"
                      @click="exportTasks"
                    >
                      <Loader2 v-if="exporting" class="mr-2 size-4 animate-spin" />
                      <Download v-else class="mr-2 size-4" />
                      Export CSV
                    </Button>
                  </div>
                </div>

                <TaskList
                  :tasks="tasks"
                  :project-key="projectKey"
                  :states="states"
                  :is-member="canWrite"
                  :selectable="canWrite"
                  :selected="selectedTasks"
                  open-in-panel
                  @updated="() => loadTasks(tasksPage)"
                  @toggle-select="toggleTaskSelection"
                />

                <div
                  v-if="tasks.length > 0"
                  class="flex flex-col gap-3 border-t pt-4 sm:flex-row sm:items-center sm:justify-between"
                >
                  <Select
                    :model-value="String(perPage)"
                    @update:model-value="handlePerPageChange"
                  >
                    <SelectTrigger size="sm" class="w-[140px]" aria-label="Tasks per page">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem
                        v-for="opt in PER_PAGE_OPTIONS"
                        :key="opt"
                        :value="String(opt)"
                      >
                        {{ opt }} per page
                      </SelectItem>
                    </SelectContent>
                  </Select>
                  <p class="text-sm text-muted-foreground sm:flex-1 sm:text-center">
                    Showing {{ tasks.length }} of {{ totalTasks }} tasks
                  </p>
                  <div v-if="tasksTotalPages > 1" class="flex items-center gap-2">
                    <Button
                      variant="outline"
                      size="sm"
                      aria-label="Previous page"
                      :disabled="tasksPage === 1"
                      @click="prevPage"
                    >
                      <ChevronLeft class="size-4" />
                    </Button>
                    <span class="text-sm">
                      Page {{ tasksPage }} of {{ tasksTotalPages }}
                    </span>
                    <Button
                      variant="outline"
                      size="sm"
                      aria-label="Next page"
                      :disabled="tasksPage >= tasksTotalPages"
                      @click="nextPage"
                    >
                      <ChevronRight class="size-4" />
                    </Button>
                  </div>
                </div>
              </template>
            </TabsContent>

            <!-- Board Tab -->
            <TabsContent value="board" class="mx-[calc(50%-(100vw-var(--app-inset,0px))/2)] mt-6 -mb-6 px-4">
              <KanbanBoard
                :tasks="boardTasks"
                :states="states"
                :members="members"
                :labels="labels"
                :project-key="projectKey"
                :is-member="canWrite"
                :group-by="groupBy"
                :current-user-id="currentUserId"
                @refresh="loadBoardTasks"
              />
            </TabsContent>

            <!-- Pages Tab -->
            <TabsContent value="pages" class="mt-6">
              <ProjectPagesTab :project-key="projectKey" :can-write="canWrite" />
            </TabsContent>

            <!-- Cycles Tab -->
            <TabsContent value="cycles" class="mt-6">
              <ProjectCyclesTab :project-key="projectKey" :can-manage="canWrite" />
            </TabsContent>

            <!-- Modules Tab -->
            <TabsContent value="modules" class="mt-6">
              <ProjectModulesTab :project-key="projectKey" :can-manage="canWrite" />
            </TabsContent>

            <!-- Members Tab -->
            <TabsContent value="members" class="mt-6 space-y-4">
              <div class="flex items-center justify-between">
                <div>
                  <h2 class="text-lg font-semibold">Project Members</h2>
                  <p class="text-sm text-muted-foreground">
                    {{ members.length }} member{{ members.length !== 1 ? "s" : "" }}
                  </p>
                </div>
                <Button v-if="isAdmin" @click="showAddMember = true">
                  <Plus class="mr-2 size-4" />
                  Add Member
                </Button>
              </div>

              <Card class="overflow-hidden py-0">
                <CardContent class="p-0">
                  <MemberList
                    :members="members"
                    :project-key="projectKey"
                    :current-user-role="currentProject.role"
                    @refresh="listMembers(projectKey)"
                  />
                </CardContent>
              </Card>
            </TabsContent>

            <!-- Views Tab -->
            <TabsContent value="views" class="mt-6 space-y-4">
              <div class="flex items-center justify-between">
                <div>
                  <h2 class="text-lg font-semibold">Saved Views</h2>
                  <p class="text-sm text-muted-foreground">
                    Filter combinations you or the team return to often.
                  </p>
                </div>
                <Button
                  v-if="isMember"
                  variant="outline"
                  @click="renameViewTarget = null; showSaveView = true"
                >
                  <Plus class="mr-2 size-4" />
                  Save current filters
                </Button>
              </div>

              <ViewsList
                :project-key="projectKey"
                :views="views"
                :active-slug="activeViewSlug"
                :current-user-id="currentUserId"
                :is-admin="isAdmin"
                @apply:view="applyView"
                @rename:view="openRenameView"
                @refresh="listViews(projectKey)"
              />
            </TabsContent>

            <!-- Stats Tab -->
            <TabsContent value="stats" class="mt-6">
              <ProjectStatsTab :project-key="projectKey" />
            </TabsContent>

            <!-- Workflow Tab -->
            <TabsContent v-if="isAdmin" value="workflow" class="mt-6">
              <WorkflowEditor :project-key="projectKey" :states="states" :members="members" />
            </TabsContent>

            <!-- Settings Tab -->
            <TabsContent
              v-if="isAdmin"
              value="settings"
              class="mt-6 lg:grid lg:grid-cols-[10rem_minmax(0,1fr)] lg:gap-10"
            >
              <SectionNav :sections="settingsSections" label="Project settings sections" />

              <div class="min-w-0 space-y-12">
                <section id="settings-general" class="scroll-mt-28 space-y-4 lg:scroll-mt-20">
                  <h2 class="text-base font-semibold">General</h2>
                  <ProjectSettings
                    :project="currentProject"
                    :is-admin="isAdmin"
                    @refresh="handleSettingsRefresh"
                  />
                </section>

                <section id="settings-tasks" class="scroll-mt-28 space-y-4 lg:scroll-mt-20">
                  <h2 class="text-base font-semibold">Tasks</h2>
                  <StatesManager
                    :states="states"
                    :project-key="projectKey"
                    :is-admin="isAdmin"
                    @refresh="listStates(projectKey)"
                    @open-workflow="activeTab = 'workflow'"
                  />
                  <LabelsManager
                    :labels="labels"
                    :project-key="projectKey"
                    :is-admin="isAdmin"
                    @refresh="listLabels(projectKey)"
                  />
                  <TemplatesManager
                    :templates="templates"
                    :labels="labels"
                    :members="members"
                    :project-key="projectKey"
                    :is-admin="isAdmin"
                    :require-template="!!currentProject?.require_template"
                    @refresh="listTemplates(projectKey)"
                  />
                </section>

                <section id="settings-integrations" class="scroll-mt-28 space-y-4 lg:scroll-mt-20">
                  <h2 class="text-base font-semibold">Integrations</h2>
                  <ProjectGitSettings :project-key="projectKey" :states="states" :is-admin="isAdmin" />
                </section>

                <section id="settings-danger" class="scroll-mt-28 space-y-4 lg:scroll-mt-20">
                  <h2 class="text-base font-semibold">Danger zone</h2>
                  <ProjectDangerZone :project="currentProject" @refresh="handleSettingsRefresh" />
                </section>
              </div>
            </TabsContent>
          </Tabs>
        </template>

        <CreateTaskDialog
          v-model:open="showCreateTask"
          project-selector
          all-workspaces
          :initial-project-key="projectKey"
          @created="handleTaskCreated"
        />

        <MoveTaskDialog
          v-model:open="showBulkMove"
          :project-key="projectKey"
          :task-numbers="Array.from(selectedTasks)"
          @moved="handleBulkMoved"
        />

        <Dialog v-model:open="showBulkDelete">
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Delete tasks</DialogTitle>
              <DialogDescription>
                Are you sure you want to delete
                <strong>{{ selectedTasks.size }}</strong>
                task{{ selectedTasks.size === 1 ? "" : "s" }}? Their subtasks in
                this project will also be deleted. This action cannot be undone.
              </DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button
                variant="outline"
                :disabled="bulkDeleting"
                @click="showBulkDelete = false"
              >
                Cancel
              </Button>
              <Button
                variant="destructive"
                :disabled="bulkDeleting"
                @click="handleBulkDelete"
              >
                <Loader2 v-if="bulkDeleting" class="mr-2 size-4 animate-spin" />
                <Trash2 v-else class="mr-2 size-4" />
                Delete
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <AddMemberDialog
          v-model:open="showAddMember"
          :project-key="projectKey"
          :existing-member-ids="existingMemberIds"
          @added="handleMemberAdded"
        />

        <SaveViewDialog
          :open="showSaveView"
          :project-key="projectKey"
          :initial="renameViewTarget ? {
            slug: renameViewTarget.slug,
            name: renameViewTarget.name,
            description: renameViewTarget.description,
            visibility: renameViewTarget.visibility,
            default_tab: renameViewTarget.default_tab,
          } : undefined"
          :current-tree="tree"
          :current-group-by="groupBy"
          :current-sort-by="sortBy"
          :current-sort-dir="sortDir"
          @update:open="(v) => { showSaveView = v; if (!v) renameViewTarget = null; }"
          @saved="(slug) => { listViews(projectKey); if (!renameViewTarget) applyView(slug); }"
        />
      </div>
    </main>
  </div>
</template>
