<script setup lang="ts">
import {
  ListTodo,
  Plus,
  Loader2,
  Lightbulb,
  ChevronLeft,
  ChevronRight,
} from "lucide-vue-next";
import type {
  FilterField,
  PaginatedTasksResponse,
  Project,
  ProjectMember,
  ProjectState,
  Task,
  WorkspaceMember,
} from "~/types";
import { renderRichText } from "~/utils/markdown";

definePageMeta({
  middleware: ["auth"],
});

useSeoMeta({ title: "Dashboard" });

const { user, getAuthHeader } = useAuth();
const { currentWorkspace, workspaces } = useWorkspaces();
// When off, "Assigned to You" (and the Create Task project
// picker) are scoped to the active workspace; when on, they span every
// workspace the user belongs to. Shared via a composable so the global Shift+C
// dialog honors the same toggle. The choice is persisted across sessions.
const { showAllWorkspaces } = useDashboardScope();

const showCreateTask = ref(false);

// Full project list for the Create Task dialog's selector.
const allProjects = ref<Project[]>([]);

async function fetchAllProjects() {
  // Direct fetch (not the shared useProjects store) so it doesn't clobber the
  // search-filtered grid above.
  try {
    const response = await fetch("/api/v1/projects?page=1&per_page=100", {
      headers: getAuthHeader(),
    });
    if (response.ok) {
      const data = await response.json();
      allProjects.value = data.projects || [];
    }
  } catch {
    // silently fail — the dialog just shows no projects to pick
  }
}

async function handleTaskCreated() {
  fetchMyTasks();
}

const {
  tree,
  setTree,
  clearAll,
  sortBy,
  sortDir,
  searchQuery,
  effectiveTree,
  hydrateFromUrl,
  encodeTree,
} = useFilterTree({ defaultSortBy: "status", defaultSortDir: "asc" });

const HIDDEN_FILTER_FIELDS: FilterField[] = ["state", "labels"];
const OPEN_STATE_TYPES = ["backlog", "unstarted", "started"];

const myTasks = ref<Task[]>([]);
const myTasksTotal = ref(0);
const myTasksLoading = ref(false);
const myTasksPage = ref(1);
const myTasksTotalPages = ref(0);
const hasFilters = computed(() => tree.value.children.length > 0 || searchQuery.value !== "");

let fetchSeq = 0;
async function fetchMyTasks() {
  const seq = ++fetchSeq;
  myTasksLoading.value = true;
  try {
    const params = new URLSearchParams({
      per_page: "20",
      page: String(myTasksPage.value),
      sort_by: sortBy.value,
      sort_dir: sortDir.value,
    });
    // Scope to the active workspace unless the user opted into all workspaces.
    if (!showAllWorkspaces.value && currentWorkspace.value) {
      params.set("workspace_id", currentWorkspace.value.id);
    }
    if (effectiveTree.value.children.length > 0) {
      params.set("f", encodeTree(effectiveTree.value));
    }
    const response = await fetch(`/api/v1/me/tasks?${params}`, {
      headers: getAuthHeader(),
    });
    if (seq !== fetchSeq) return;
    if (response.ok) {
      const data: PaginatedTasksResponse = await response.json();
      if (data.total_pages > 0 && myTasksPage.value > data.total_pages) {
        myTasksPage.value = data.total_pages;
        return await fetchMyTasks();
      }
      myTasksTotalPages.value = data.total_pages;
      myTasks.value = data.tasks || [];
      myTasksTotal.value = data.total;
      fetchStatesForMyTasks();
    }
  } catch {
    // silently fail
  } finally {
    if (seq === fetchSeq) myTasksLoading.value = false;
  }
}

const hydrated = ref(false);

// Refetch "Assigned to You" when the workspace scope, filters or sort change.
watch(
  [currentWorkspace, showAllWorkspaces, effectiveTree, sortBy, sortDir],
  () => {
    if (!hydrated.value) return;
    myTasksPage.value = 1;
    fetchMyTasks();
  },
  { deep: true }
);

watch([currentWorkspace, showAllWorkspaces, workspaces], () => fetchFilterMembers());

function goToMyTasksPage(p: number) {
  myTasksPage.value = p;
  fetchMyTasks();
}

// People offered by the assignee / creator filters: members of the workspaces in scope.
const filterMembers = ref<ProjectMember[]>([]);

async function fetchFilterMembers() {
  const scoped = !showAllWorkspaces.value && currentWorkspace.value
    ? [currentWorkspace.value]
    : workspaces.value;
  const lists = await Promise.all(
    scoped.map(async (w) => {
      try {
        const res = await fetch(`/api/v1/workspaces/${w.workspace_key}/members`, {
          headers: getAuthHeader(),
        });
        return res.ok ? ((await res.json()) as WorkspaceMember[]) : [];
      } catch {
        return [];
      }
    })
  );
  const seen = new Map<string, ProjectMember>();
  for (const m of lists.flat()) {
    if (!seen.has(m.user_id)) seen.set(m.user_id, { ...m, deactivated: false });
  }
  filterMembers.value = [...seen.values()].sort((x, y) =>
    `${x.first_name} ${x.last_name}`.localeCompare(`${y.first_name} ${y.last_name}`)
  );
}

// Per-project state lists, loaded lazily for the projects that own the user's
// tasks. TaskCard needs these to offer the inline state selector.
const statesByProject = ref<Record<string, ProjectState[]>>({});

// Whether the user can edit a project's tasks (admins and members can), keyed
// by project_key. Derived from the full project list we already fetch.
const isMemberByProject = computed<Record<string, boolean>>(() => {
  const map: Record<string, boolean> = {};
  for (const p of allProjects.value) {
    map[p.project_key] = p.role === "admin" || p.role === "member";
  }
  return map;
});

// Workspace name per project_key, for the dashboard task list's workspace column.
// Resolved from the full project list + the workspaces the user can see.
const workspaceByProject = computed<Record<string, string>>(() => {
  const nameById: Record<string, string> = {};
  for (const w of workspaces.value) nameById[w.id] = w.name;
  const map: Record<string, string> = {};
  for (const p of allProjects.value) {
    map[p.project_key] = nameById[p.workspace_id] ?? "";
  }
  return map;
});

async function fetchStatesForMyTasks() {
  const keys = [...new Set(myTasks.value.map((t) => t.project_key))];
  const missing = keys.filter((k) => !statesByProject.value[k]);
  await Promise.all(
    missing.map(async (key) => {
      try {
        const res = await fetch(`/api/v1/projects/${key}/states`, {
          headers: getAuthHeader(),
        });
        if (res.ok) {
          statesByProject.value[key] = await res.json();
        }
      } catch {
        // ignore — that project's rows simply stay read-only
      }
    })
  );
}

// Tips
const { ssoProviders, fetchSSOProviders, fetchDashboardMessage } = useSettings();

const dashboardMessage = ref("");
const renderedDashboardMessage = computed(() => renderRichText(dashboardMessage.value));

const userSSOProvider = computed(() =>
  ssoProviders.value.providers.find((p) => p.slug === user.value?.auth_provider)
);

const tips: { id: string; show: () => boolean }[] = [
  {
    id: "avatar-sso",
    show: () => {
      return !user.value?.avatar_url && !!userSSOProvider.value;
    },
  },
];

const currentTip = ref<string | null>(null);

onDataChanged(() => {
  fetchAllProjects();
  fetchMyTasks();
});

onMounted(async () => {
  fetchAllProjects();
  await hydrateFromUrl();
  hydrated.value = true;
  fetchMyTasks();
  fetchFilterMembers();
  fetchDashboardMessage().then((content) => (dashboardMessage.value = content));
  await fetchSSOProviders();

  const applicable = tips.filter((t) => t.show());
  if (applicable.length > 0) {
    currentTip.value = applicable[Math.floor(Math.random() * applicable.length)].id;
  }
});
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <Navbar />

    <main id="main-content" class="flex-1">
      <div class="mx-auto max-w-6xl px-6 py-12">
        <!-- Welcome Section -->
        <div class="mb-8">
          <h1 class="text-3xl font-bold tracking-tight">
            Welcome back, {{ user?.first_name }}!
          </h1>
          <p class="mt-2 text-muted-foreground">
            Here's an overview of your projects and tasks
          </p>
          <div
            v-if="dashboardMessage"
            class="prose prose-sm mt-4 max-w-none rounded-lg border bg-muted/40 px-4 py-3 dark:prose-invert [&>*:first-child]:mt-0 [&>*:last-child]:mb-0"
            v-html="renderedDashboardMessage"
          />
        </div>

        <!-- Tip -->
        <div
          v-if="currentTip"
          class="mb-8 flex items-center gap-3 rounded-lg bg-amber-500/10 px-4 py-3 text-sm text-amber-700 dark:text-amber-400"
        >
          <Lightbulb class="size-4 shrink-0" />
          <span v-if="currentTip === 'avatar-sso'">
            <span class="font-semibold">Tip:</span> You can set your profile picture on
            <a
              v-if="userSSOProvider?.account_url"
              :href="userSSOProvider.account_url"
              target="_blank"
              rel="noopener noreferrer"
              class="underline underline-offset-2 hover:text-amber-900 dark:hover:text-amber-300"
            >{{ userSSOProvider.name }}</a><span v-else>{{ userSSOProvider?.name }}</span>
            to make sure it shows up on your avatar across Bureaucat.
          </span>
        </div>

        <!-- Assigned to You -->
        <div>
          <div class="mb-4 flex items-center justify-between">
            <h2 class="flex items-center gap-2 text-lg font-semibold">
              <ListTodo class="size-5" />
              Assigned to You
              <span v-if="myTasksTotal > 0" class="text-sm font-normal text-muted-foreground">
                ({{ myTasksTotal }})
              </span>
            </h2>
            <div class="flex items-center gap-4">
              <div class="flex items-center gap-2">
                <Switch
                  id="all-workspaces"
                  :checked="showAllWorkspaces"
                  aria-label="Show projects and tasks from all workspaces"
                  @update:checked="showAllWorkspaces = $event"
                />
                <Label for="all-workspaces" class="cursor-pointer text-xs text-muted-foreground">
                  {{ showAllWorkspaces ? "Showing all workspaces" : "Current workspace only" }}
                </Label>
              </div>
              <Button size="sm" :disabled="allProjects.length === 0" @click="showCreateTask = true">
                <Plus class="mr-1.5 size-4" />
                Create Task
              </Button>
            </div>
          </div>

          <FilterBar
            class="mb-4"
            :tree="tree"
            :search-query="searchQuery"
            :sort-by="sortBy"
            :sort-dir="sortDir"
            group-by="state"
            :states="[]"
            :labels="[]"
            :members="filterMembers"
            :hidden-fields="HIDDEN_FILTER_FIELDS"
            :state-types="OPEN_STATE_TYPES"
            @update:tree="(t) => setTree(t)"
            @update:search-query="(v) => (searchQuery = v)"
            @update:sort-by="(v) => (sortBy = v)"
            @update:sort-dir="(v) => (sortDir = v)"
            @reset="clearAll"
          />

          <div v-if="myTasksLoading && myTasks.length === 0" class="flex items-center justify-center py-8">
            <Loader2 class="size-6 animate-spin text-muted-foreground" />
          </div>

          <div
            v-else-if="myTasks.length === 0"
            class="rounded-lg border border-dashed py-8 text-center text-sm text-muted-foreground"
          >
            {{ hasFilters ? "No assigned tasks match these filters" : "No tasks assigned to you" }}
          </div>

          <TaskList
            v-else
            :tasks="myTasks"
            :states-by-project="statesByProject"
            :is-member-by-project="isMemberByProject"
            :show-workspace="showAllWorkspaces"
            :workspace-by-project="workspaceByProject"
            open-in-panel
            @updated="fetchMyTasks"
          />

          <div
            v-if="myTasksTotalPages > 1"
            class="mt-4 flex items-center justify-end gap-2"
          >
            <Button
              variant="outline"
              size="sm"
              :disabled="myTasksLoading || myTasksPage <= 1"
              @click="goToMyTasksPage(myTasksPage - 1)"
            >
              <ChevronLeft class="mr-1 size-4" />
              Prev
            </Button>
            <span class="text-sm text-muted-foreground">
              Page {{ myTasksPage }} of {{ myTasksTotalPages }}
            </span>
            <Button
              variant="outline"
              size="sm"
              :disabled="myTasksLoading || myTasksPage >= myTasksTotalPages"
              @click="goToMyTasksPage(myTasksPage + 1)"
            >
              Next
              <ChevronRight class="ml-1 size-4" />
            </Button>
          </div>
        </div>

        <CreateTaskDialog
          v-model:open="showCreateTask"
          project-selector
          :all-workspaces="showAllWorkspaces"
          @created="handleTaskCreated"
        />
      </div>
    </main>
  </div>
</template>
