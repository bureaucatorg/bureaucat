import { toast } from "vue-sonner";
import type {
  Task,
  Subtask,
  SubtaskCandidate,
  TaskBlockers,
  BlockerRelation,
  PaginatedTasksResponse,
  CreateTaskRequest,
  UpdateTaskRequest,
  MoveTasksResponse,
  DeleteTasksResponse,
  FilterTree,
  SortKey,
  SortDir,
} from "~/types";

interface TasksState {
  tasks: Task[];
  currentTask: Task | null;
  loading: boolean;
  total: number;
  page: number;
  perPage: number;
  totalPages: number;
}

const state = reactive<TasksState>({
  tasks: [],
  currentTask: null,
  loading: false,
  total: 0,
  page: 1,
  perPage: 20,
  totalPages: 0,
});

function encodeTreeParam(tree: FilterTree): string {
  const bytes = new TextEncoder().encode(JSON.stringify(tree));
  let bin = "";
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

export interface ListTasksOptions {
  tree?: FilterTree;
  sortBy?: SortKey;
  sortDir?: SortDir;
  /**
   * When provided, the server hydrates the filter from this saved view if
   * `tree` is empty. Safe to set alongside a tree for informational purposes.
   */
  viewSlug?: string | null;
}

export function useTasks() {
  const { getAuthHeader } = useAuth();

  function buildQueryString(
    page: number,
    perPage: number,
    opts: ListTasksOptions
  ): string {
    const params = new URLSearchParams();
    params.set("page", page.toString());
    params.set("per_page", perPage.toString());
    if (opts.tree && opts.tree.children.length > 0) {
      params.set("f", encodeTreeParam(opts.tree));
    }
    if (opts.sortBy) params.set("sort_by", opts.sortBy);
    if (opts.sortDir) params.set("sort_dir", opts.sortDir);
    if (opts.viewSlug) params.set("view", opts.viewSlug);
    return params.toString();
  }

  async function listTasks(
    projectKey: string,
    page = 1,
    perPage = 20,
    opts: ListTasksOptions = {}
  ): Promise<{ success: boolean; data?: PaginatedTasksResponse; error?: string }> {
    try {
      state.loading = true;
      const queryString = buildQueryString(page, perPage, opts);
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks?${queryString}`,
        { headers: getAuthHeader() }
      );

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to fetch tasks" };
      }

      const data: PaginatedTasksResponse = await response.json();
      state.tasks = data.tasks || [];
      state.total = data.total;
      state.page = data.page;
      state.perPage = data.per_page;
      state.totalPages = data.total_pages;
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    } finally {
      state.loading = false;
    }
  }

  // Fetch every task matching the given filter/sort by walking all pages.
  // Does NOT touch the shared reactive state, so it is safe to call while a
  // paginated view is on screen (e.g. for an export).
  async function fetchAllTasks(
    projectKey: string,
    opts: ListTasksOptions = {},
    limit = Infinity
  ): Promise<{ success: boolean; data?: Task[]; error?: string }> {
    const perPage = Math.min(100, limit);
    const all: Task[] = [];
    try {
      let page = 1;
      let totalPages = 1;
      do {
        const queryString = buildQueryString(page, perPage, opts);
        const response = await fetch(
          `/api/v1/projects/${projectKey}/tasks?${queryString}`,
          { headers: getAuthHeader() }
        );
        if (!response.ok) {
          const error = await response.json().catch(() => ({}));
          return { success: false, error: error.message || "Failed to fetch tasks" };
        }
        const data: PaginatedTasksResponse = await response.json();
        all.push(...(data.tasks || []));
        totalPages = data.total_pages;
        page++;
      } while (page <= totalPages && all.length < limit);
      return { success: true, data: all.slice(0, limit) };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function createTask(
    projectKey: string,
    data: CreateTaskRequest
  ): Promise<{ success: boolean; data?: Task; error?: string }> {
    try {
      const response = await fetch(`/api/v1/projects/${projectKey}/tasks`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        body: JSON.stringify(data),
      });

      if (!response.ok) {
        const error = await response.json();
        return { success: false, error: error.message || "Failed to create task" };
      }

      const task: Task = await response.json();
      return { success: true, data: task };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function getTask(
    projectKey: string,
    taskNum: number
  ): Promise<{ success: boolean; data?: Task; error?: string }> {
    try {
      const response = await fetch(`/api/v1/projects/${projectKey}/tasks/${taskNum}`, {
        headers: getAuthHeader(),
      });

      if (!response.ok) {
        const error = await response.json();
        return { success: false, error: error.message || "Failed to fetch task" };
      }

      const task: Task = await response.json();
      state.currentTask = task;
      return { success: true, data: task };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateTask(
    projectKey: string,
    taskNum: number,
    data: UpdateTaskRequest
  ): Promise<{ success: boolean; data?: Task; error?: string }> {
    try {
      const response = await fetch(`/api/v1/projects/${projectKey}/tasks/${taskNum}`, {
        method: "PATCH",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        body: JSON.stringify(data),
      });

      if (!response.ok) {
        const error = await response.json();
        return { success: false, error: error.message || "Failed to update task" };
      }

      const task: Task = await response.json();
      if (data.state_id && task.state_id !== data.state_id) {
        toast.info(`The workflow moved this task on to ${task.state_name}`);
      }

      // Only sync currentTask when it's the one being edited — otherwise editing
      // a related task (e.g. a subtask from its parent's page) would clobber the
      // parent bound to the detail view.
      if (state.currentTask?.id === task.id) {
        state.currentTask = task;
      }

      // Update task in list if present
      const idx = state.tasks.findIndex((t) => t.id === task.id);
      if (idx !== -1) {
        state.tasks[idx] = task;
      }

      return { success: true, data: task };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function deleteTask(
    projectKey: string,
    taskNum: number
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(`/api/v1/projects/${projectKey}/tasks/${taskNum}`, {
        method: "DELETE",
        headers: getAuthHeader(),
      });

      if (!response.ok) {
        const error = await response.json();
        return { success: false, error: error.message || "Failed to delete task" };
      }

      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Followers (current user only)
  async function setFollowing(
    projectKey: string,
    taskNum: number,
    follow: boolean
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/follow`,
        {
          method: follow ? "POST" : "DELETE",
          headers: getAuthHeader(),
        }
      );

      if (!response.ok) {
        const error = await response.json();
        return { success: false, error: error.message || "Failed to update follow status" };
      }

      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Assignees
  async function addAssignee(
    projectKey: string,
    taskNum: number,
    userId: string
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/assignees`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            ...getAuthHeader(),
          },
          body: JSON.stringify({ user_id: userId }),
        }
      );

      if (!response.ok) {
        const error = await response.json();
        return { success: false, error: error.message || "Failed to add assignee" };
      }

      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function removeAssignee(
    projectKey: string,
    taskNum: number,
    userId: string
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/assignees/${userId}`,
        {
          method: "DELETE",
          headers: getAuthHeader(),
        }
      );

      if (!response.ok) {
        const error = await response.json();
        return { success: false, error: error.message || "Failed to remove assignee" };
      }

      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Labels
  async function addLabel(
    projectKey: string,
    taskNum: number,
    labelId: string
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/labels`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            ...getAuthHeader(),
          },
          body: JSON.stringify({ label_id: labelId }),
        }
      );

      if (!response.ok) {
        const error = await response.json();
        return { success: false, error: error.message || "Failed to add label" };
      }

      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function removeLabel(
    projectKey: string,
    taskNum: number,
    labelId: string
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/labels/${labelId}`,
        {
          method: "DELETE",
          headers: getAuthHeader(),
        }
      );

      if (!response.ok) {
        const error = await response.json();
        return { success: false, error: error.message || "Failed to remove label" };
      }

      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Move
  async function moveTask(
    projectKey: string,
    taskNum: number,
    targetProjectKey: string
  ): Promise<{ success: boolean; data?: Task; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/move`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            ...getAuthHeader(),
          },
          body: JSON.stringify({ target_project_key: targetProjectKey }),
        }
      );

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to move task" };
      }

      const task: Task = await response.json();
      return { success: true, data: task };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function moveTasks(
    projectKey: string,
    taskNumbers: number[],
    targetProjectKey: string
  ): Promise<{ success: boolean; data?: MoveTasksResponse; error?: string }> {
    try {
      const response = await fetch(`/api/v1/projects/${projectKey}/tasks/move`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        body: JSON.stringify({
          target_project_key: targetProjectKey,
          task_numbers: taskNumbers,
        }),
      });

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to move tasks" };
      }

      const data: MoveTasksResponse = await response.json();
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Bulk delete (admin only, enforced server-side).
  async function deleteTasks(
    projectKey: string,
    taskNumbers: number[]
  ): Promise<{ success: boolean; data?: DeleteTasksResponse; error?: string }> {
    try {
      const response = await fetch(`/api/v1/projects/${projectKey}/tasks/delete`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        body: JSON.stringify({ task_numbers: taskNumbers }),
      });

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to delete tasks" };
      }

      const data: DeleteTasksResponse = await response.json();
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Subtasks
  async function listSubtasks(
    projectKey: string,
    taskNum: number
  ): Promise<{ success: boolean; data?: Subtask[]; hidden?: number; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/subtasks`,
        { headers: getAuthHeader() }
      );

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to fetch subtasks" };
      }

      const data: Subtask[] = await response.json();
      const hidden = Number(response.headers.get("X-Hidden-Count") ?? 0);
      return { success: true, data, hidden };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Candidate tasks for the "attach existing task as a subtask" picker.
  async function listSubtaskCandidates(
    projectKey: string,
    parentTaskNum: number,
    search = "",
    limit = 100
  ): Promise<{ success: boolean; data?: SubtaskCandidate[]; error?: string }> {
    try {
      const params = new URLSearchParams({ limit: String(limit) });
      if (search) params.set("search", search);
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${parentTaskNum}/subtasks/candidates?${params}`,
        { headers: getAuthHeader() }
      );
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to fetch tasks" };
      }
      const data: SubtaskCandidate[] = await response.json();
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Attach existing tasks (by UUID) as subtasks of a parent, re-parenting any
  // that already belong to another parent.
  async function attachSubtasks(
    projectKey: string,
    parentTaskNum: number,
    taskIds: string[]
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${parentTaskNum}/subtasks`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json", ...getAuthHeader() },
          body: JSON.stringify({ task_ids: taskIds }),
        }
      );
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to attach subtasks" };
      }
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Detach a subtask (by UUID) from its parent; it becomes a top-level task.
  async function detachSubtask(
    projectKey: string,
    parentTaskNum: number,
    subtaskId: string
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${parentTaskNum}/subtasks/${subtaskId}`,
        { method: "DELETE", headers: getAuthHeader() }
      );
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to detach subtask" };
      }
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Blockers
  async function listBlockers(
    projectKey: string,
    taskNum: number
  ): Promise<{ success: boolean; data?: TaskBlockers; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/blockers`,
        { headers: getAuthHeader() }
      );
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to fetch blockers" };
      }
      const data: TaskBlockers = await response.json();
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function listBlockerCandidates(
    projectKey: string,
    taskNum: number,
    search = "",
    limit = 100
  ): Promise<{ success: boolean; data?: SubtaskCandidate[]; error?: string }> {
    try {
      const params = new URLSearchParams({ limit: String(limit) });
      if (search) params.set("search", search);
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/blockers/candidates?${params}`,
        { headers: getAuthHeader() }
      );
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to fetch tasks" };
      }
      const data: SubtaskCandidate[] = await response.json();
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function addBlockers(
    projectKey: string,
    taskNum: number,
    taskIds: string[],
    relation: BlockerRelation
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/blockers`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json", ...getAuthHeader() },
          body: JSON.stringify({ task_ids: taskIds, relation }),
        }
      );
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to add blockers" };
      }
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function removeBlocker(
    projectKey: string,
    taskNum: number,
    otherTaskId: string
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/projects/${projectKey}/tasks/${taskNum}/blockers/${otherTaskId}`,
        { method: "DELETE", headers: getAuthHeader() }
      );
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to remove blocker" };
      }
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  function clearCurrentTask() {
    state.currentTask = null;
  }

  return {
    // State (readonly)
    tasks: computed(() => state.tasks),
    currentTask: computed(() => state.currentTask),
    loading: computed(() => state.loading),
    total: computed(() => state.total),
    page: computed(() => state.page),
    perPage: computed(() => state.perPage),
    totalPages: computed(() => state.totalPages),

    // Tasks CRUD
    listTasks,
    fetchAllTasks,
    createTask,
    getTask,
    updateTask,
    deleteTask,

    // Followers
    setFollowing,

    // Assignees
    addAssignee,
    removeAssignee,

    // Labels
    addLabel,
    removeLabel,

    // Move
    moveTask,
    moveTasks,

    // Bulk delete
    deleteTasks,

    // Subtasks
    listSubtasks,
    listSubtaskCandidates,
    attachSubtasks,
    detachSubtask,

    // Blockers
    listBlockers,
    listBlockerCandidates,
    addBlockers,
    removeBlocker,

    // Utils
    clearCurrentTask,
  };
}
