<script setup lang="ts">
import {
  ListTodo,
  Plus,
  Loader2,
  Lightbulb,
  ChevronLeft,
  ChevronRight,
} from "lucide-vue-next";
import type { Project, Task, ProjectState } from "~/types";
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

// My Tasks
interface MyTaskAssignee {
  id: string;
  user_id: string;
  username: string;
  first_name: string;
  last_name: string;
  avatar_url?: string;
}

interface MyTask {
  id: string;
  project_key: string;
  task_number: number;
  task_id: string;
  title: string;
  state_id: string;
  state_name: string;
  state_type: string;
  state_color: string;
  priority: number;
  assignees: MyTaskAssignee[];
  comment_count: number;
}

interface MyTasksResponse {
  tasks: MyTask[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
}

const myTasks = ref<MyTask[]>([]);
const myTasksTotal = ref(0);
const myTasksLoading = ref(false);
const myTasksPage = ref(1);
const myTasksTotalPages = ref(0);

// Adapt the dashboard's lightweight MyTask shape to the full Task shape so we
// can render the shared TaskList/TaskCard component. Fields the dashboard API
// doesn't return (creator, timestamps) are left empty — TaskCard treats them
// as absent (assignees-only avatars).
const myTasksAsTask = computed<Task[]>(() =>
  myTasks.value.map((t) => ({
    id: t.id,
    project_key: t.project_key,
    task_number: t.task_number,
    task_id: t.task_id,
    title: t.title,
    state_id: t.state_id,
    state_name: t.state_name,
    state_type: t.state_type,
    state_color: t.state_color,
    priority: t.priority,
    created_by: "",
    creator_username: "",
    creator_first_name: "",
    creator_last_name: "",
    assignees: t.assignees.map((a) => ({
      id: a.id,
      user_id: a.user_id,
      username: a.username,
      email: "",
      first_name: a.first_name,
      last_name: a.last_name,
      avatar_url: a.avatar_url,
    })),
    comment_count: t.comment_count,
    created_at: "",
    updated_at: "",
  }))
);

async function fetchMyTasks() {
  myTasksLoading.value = true;
  try {
    let url = `/api/v1/me/tasks?per_page=20&page=${myTasksPage.value}`;
    // Scope to the active workspace unless the user opted into all workspaces.
    if (!showAllWorkspaces.value && currentWorkspace.value) {
      url += `&workspace_id=${currentWorkspace.value.id}`;
    }
    const response = await fetch(url, {
      headers: getAuthHeader(),
    });
    if (response.ok) {
      const data: MyTasksResponse = await response.json();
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
    myTasksLoading.value = false;
  }
}

// Refetch "Assigned to You" when the workspace changes or the all-workspaces
// toggle flips (both affect the workspace_id scope).
watch([currentWorkspace, showAllWorkspaces], () => {
  myTasksPage.value = 1;
  fetchMyTasks();
});

function goToMyTasksPage(p: number) {
  myTasksPage.value = p;
  fetchMyTasks();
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

const tips: { id: string; show: () => boolean }[] = [
  {
    id: "avatar-sso",
    show: () => {
      const provider = user.value?.auth_provider;
      return !user.value?.avatar_url && !!provider && ssoProviders.value[provider];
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
  fetchMyTasks();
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
              v-if="user?.auth_provider === 'zitadel' && ssoProviders.zitadel_url"
              :href="`${ssoProviders.zitadel_url}/ui/console/users/me?id=general`"
              target="_blank"
              rel="noopener noreferrer"
              class="underline underline-offset-2 hover:text-amber-900 dark:hover:text-amber-300"
            >Zitadel</a><span v-else-if="user?.auth_provider === 'zitadel'">Zitadel</span><span v-else>Google</span>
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

          <div v-if="myTasksLoading && myTasks.length === 0" class="flex items-center justify-center py-8">
            <Loader2 class="size-6 animate-spin text-muted-foreground" />
          </div>

          <div
            v-else-if="myTasks.length === 0"
            class="rounded-lg border border-dashed py-8 text-center text-sm text-muted-foreground"
          >
            No tasks assigned to you
          </div>

          <TaskList
            v-else
            :tasks="myTasksAsTask"
            :states-by-project="statesByProject"
            :is-member-by-project="isMemberByProject"
            :show-workspace="showAllWorkspaces"
            :workspace-by-project="workspaceByProject"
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
