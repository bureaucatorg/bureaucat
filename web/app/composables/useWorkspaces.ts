import type {
  Workspace,
  WorkspaceMember,
  WorkspaceMemberProject,
  WorkspaceRole,
  PaginatedWorkspacesResponse,
  PaginatedProjectsResponse,
  CreateWorkspaceRequest,
  UpdateWorkspaceRequest,
  AddWorkspaceMemberRequest,
} from "~/types";

interface WorkspacesState {
  workspaces: Workspace[];
  currentWorkspace: Workspace | null;
  loading: boolean;
}

const STORAGE_KEY = "bureaucat.currentWorkspaceId";

// Singleton state, mirroring useAuth/useProjects.
const state = reactive<WorkspacesState>({
  workspaces: [],
  currentWorkspace: null,
  loading: false,
});

function persistCurrent(id: string | null) {
  if (typeof window === "undefined") return;
  if (id) {
    localStorage.setItem(STORAGE_KEY, id);
  } else {
    localStorage.removeItem(STORAGE_KEY);
  }
}

function readPersistedId(): string | null {
  if (typeof window === "undefined") return null;
  return localStorage.getItem(STORAGE_KEY);
}

export function useWorkspaces() {
  const { getAuthHeader, user } = useAuth();

  const isGlobalAdmin = computed(() => user.value?.user_type === "admin");

  function canManage(ws: Workspace | null | undefined): boolean {
    return isGlobalAdmin.value || ws?.role === "admin";
  }

  // Fetch all workspaces the user can see and (re)select the current one:
  // the persisted choice if still valid, otherwise the first workspace.
  async function listWorkspaces(): Promise<{ success: boolean; error?: string }> {
    try {
      state.loading = true;
      const response = await fetch("/api/v1/workspaces?page=1&per_page=100", {
        headers: getAuthHeader(),
      });

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to fetch workspaces" };
      }

      const data: PaginatedWorkspacesResponse = await response.json();
      state.workspaces = data.workspaces || [];

      const persistedId = readPersistedId();
      const match = state.workspaces.find((w) => w.id === persistedId);
      const next = match ?? state.workspaces[0] ?? null;
      setCurrentWorkspace(next);

      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    } finally {
      state.loading = false;
    }
  }

  function setCurrentWorkspace(workspace: Workspace | null) {
    state.currentWorkspace = workspace;
    persistCurrent(workspace?.id ?? null);
  }

  async function createWorkspace(
    data: CreateWorkspaceRequest
  ): Promise<{ success: boolean; data?: Workspace; error?: string }> {
    try {
      const response = await fetch("/api/v1/workspaces", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...getAuthHeader() },
        body: JSON.stringify(data),
      });

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to create workspace" };
      }

      const workspace: Workspace = await response.json();
      state.workspaces = [...state.workspaces, workspace].sort((a, b) =>
        a.name.localeCompare(b.name)
      );
      return { success: true, data: workspace };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateWorkspace(
    workspaceKey: string,
    data: UpdateWorkspaceRequest
  ): Promise<{ success: boolean; data?: Workspace; error?: string }> {
    try {
      const response = await fetch(`/api/v1/workspaces/${workspaceKey}`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json", ...getAuthHeader() },
        body: JSON.stringify(data),
      });

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to update workspace" };
      }

      const workspace: Workspace = await response.json();
      state.workspaces = state.workspaces.map((w) => (w.id === workspace.id ? workspace : w));
      if (state.currentWorkspace?.id === workspace.id) {
        state.currentWorkspace = workspace;
      }
      return { success: true, data: workspace };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function deleteWorkspace(
    workspaceKey: string
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(`/api/v1/workspaces/${workspaceKey}`, {
        method: "DELETE",
        headers: getAuthHeader(),
      });

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to delete workspace" };
      }

      const deleted = state.workspaces.find((w) => w.workspace_key === workspaceKey);
      state.workspaces = state.workspaces.filter((w) => w.workspace_key !== workspaceKey);
      if (deleted && state.currentWorkspace?.id === deleted.id) {
        setCurrentWorkspace(state.workspaces[0] ?? null);
      }
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function getJSON<T>(url: string, fallback: string): Promise<{ success: boolean; data?: T; error?: string; response?: Response }> {
    try {
      const response = await fetch(url, { headers: getAuthHeader() });
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || fallback };
      }
      return { success: true, data: await response.json(), response };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // One page of the workspace directory; leaves the switcher's list alone.
  function fetchWorkspacePage(page: number, perPage: number, search = "") {
    const params = new URLSearchParams({ page: String(page), per_page: String(perPage) });
    if (search) params.set("search", search);
    return getJSON<PaginatedWorkspacesResponse>(`/api/v1/workspaces?${params}`, "Failed to fetch workspaces");
  }

  function getWorkspace(workspaceKey: string) {
    return getJSON<Workspace>(`/api/v1/workspaces/${workspaceKey}`, "Failed to fetch workspace");
  }

  function listWorkspaceProjects(workspaceId: string, page: number, perPage: number, search = "") {
    const params = new URLSearchParams({
      page: String(page),
      per_page: String(perPage),
      workspace_id: workspaceId,
    });
    if (search) params.set("search", search);
    return getJSON<PaginatedProjectsResponse>(`/api/v1/projects?${params}`, "Failed to fetch projects");
  }

  // Members
  async function fetchMembers(
    workspaceKey: string,
    page: number,
    perPage: number,
    search = ""
  ): Promise<{ success: boolean; data?: WorkspaceMember[]; total?: number; error?: string }> {
    const params = new URLSearchParams({ page: String(page), per_page: String(perPage) });
    if (search) params.set("search", search);
    const result = await getJSON<WorkspaceMember[]>(
      `/api/v1/workspaces/${workspaceKey}/members?${params}`,
      "Failed to fetch members"
    );
    if (!result.success) return { success: false, error: result.error };
    const total = Number(result.response?.headers.get("X-Total-Count") ?? result.data?.length ?? 0);
    return { success: true, data: result.data ?? [], total };
  }

  function fetchAllMembers(workspaceKey: string) {
    return getJSON<WorkspaceMember[]>(`/api/v1/workspaces/${workspaceKey}/members`, "Failed to fetch members");
  }

  async function addMember(
    workspaceKey: string,
    data: AddWorkspaceMemberRequest
  ): Promise<{ success: boolean; data?: WorkspaceMember; error?: string }> {
    try {
      const response = await fetch(`/api/v1/workspaces/${workspaceKey}/members`, {
        method: "POST",
        headers: { "Content-Type": "application/json", ...getAuthHeader() },
        body: JSON.stringify(data),
      });

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to add member" };
      }

      const member: WorkspaceMember = await response.json();
      return { success: true, data: member };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateMemberRole(
    workspaceKey: string,
    userId: string,
    role: WorkspaceRole
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(`/api/v1/workspaces/${workspaceKey}/members/${userId}`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json", ...getAuthHeader() },
        body: JSON.stringify({ role }),
      });

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to update role" };
      }
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function listMemberProjects(
    workspaceKey: string,
    userId: string
  ): Promise<{ success: boolean; data?: WorkspaceMemberProject[]; error?: string }> {
    try {
      const response = await fetch(
        `/api/v1/workspaces/${workspaceKey}/members/${userId}/projects`,
        { headers: getAuthHeader() }
      );

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to load projects" };
      }
      return { success: true, data: await response.json() };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function removeMember(
    workspaceKey: string,
    userId: string
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(`/api/v1/workspaces/${workspaceKey}/members/${userId}`, {
        method: "DELETE",
        headers: getAuthHeader(),
      });

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to remove member" };
      }

      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // Search the user directory to pick someone to add as a workspace member.
  async function searchUsers(
    workspaceKey: string,
    query: string
  ): Promise<{
    success: boolean;
    data?: Array<{
      id: string;
      username: string;
      email: string;
      first_name: string;
      last_name: string;
    }>;
    error?: string;
  }> {
    try {
      const params = new URLSearchParams({ q: query });
      const response = await fetch(
        `/api/v1/workspaces/${workspaceKey}/members/search?${params}`,
        { headers: getAuthHeader() }
      );

      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || "Failed to search users" };
      }

      const data = await response.json();
      return { success: true, data: data.users ?? [] };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  function clearWorkspaces() {
    state.workspaces = [];
    state.currentWorkspace = null;
  }

  return {
    // State (readonly)
    workspaces: computed(() => state.workspaces),
    currentWorkspace: computed(() => state.currentWorkspace),
    loading: computed(() => state.loading),
    isGlobalAdmin,
    canManageCurrent: computed(() => canManage(state.currentWorkspace)),

    // Methods
    listWorkspaces,
    setCurrentWorkspace,
    createWorkspace,
    updateWorkspace,
    deleteWorkspace,
    fetchWorkspacePage,
    getWorkspace,
    listWorkspaceProjects,
    fetchMembers,
    fetchAllMembers,
    canManage,
    addMember,
    removeMember,
    updateMemberRole,
    listMemberProjects,
    searchUsers,
    clearWorkspaces,
  };
}
