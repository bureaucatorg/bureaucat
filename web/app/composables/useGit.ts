import type {
  GitConnection,
  GitConnectionRequest,
  ProjectGitSettings,
  TaskLink,
  TaskPullRequestList,
} from "~/types";

type Result<T> = { success: boolean; data?: T; error?: string };

export function useGit() {
  const { getAuthHeader } = useAuth();

  async function request<T>(url: string, init: RequestInit, fallback: string): Promise<Result<T>> {
    try {
      const response = await fetch(url, {
        ...init,
        headers: { "Content-Type": "application/json", ...getAuthHeader() },
        credentials: "include",
      });
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || fallback };
      }
      if (response.status === 204) return { success: true };
      return { success: true, data: (await response.json()) as T };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  const connectionsURL = (workspaceKey: string) => `/api/v1/workspaces/${workspaceKey}/git/connections`;

  function listConnections(workspaceKey: string) {
    return request<GitConnection[]>(connectionsURL(workspaceKey), { method: "GET" }, "Failed to load connections");
  }

  function createConnection(workspaceKey: string, data: GitConnectionRequest) {
    return request<GitConnection>(
      connectionsURL(workspaceKey),
      { method: "POST", body: JSON.stringify(data) },
      "Failed to create connection"
    );
  }

  function updateConnection(workspaceKey: string, id: string, data: GitConnectionRequest) {
    return request<GitConnection>(
      `${connectionsURL(workspaceKey)}/${id}`,
      { method: "PATCH", body: JSON.stringify(data) },
      "Failed to update connection"
    );
  }

  function rotateSecret(workspaceKey: string, id: string) {
    return request<GitConnection>(
      `${connectionsURL(workspaceKey)}/${id}/rotate_secret`,
      { method: "POST" },
      "Failed to rotate secret"
    );
  }

  function deleteConnection(workspaceKey: string, id: string) {
    return request<void>(`${connectionsURL(workspaceKey)}/${id}`, { method: "DELETE" }, "Failed to delete connection");
  }

  function getProjectGitSettings(projectKey: string) {
    return request<ProjectGitSettings>(
      `/api/v1/projects/${projectKey}/git/settings`,
      { method: "GET" },
      "Failed to load git settings"
    );
  }

  function updateProjectGitSettings(projectKey: string, autoClose: boolean, closeStateId: string | null) {
    return request<ProjectGitSettings>(
      `/api/v1/projects/${projectKey}/git/settings`,
      { method: "PUT", body: JSON.stringify({ auto_close: autoClose, close_state_id: closeStateId }) },
      "Failed to save git settings"
    );
  }

  function listTaskPullRequests(projectKey: string, taskNum: number) {
    return request<TaskPullRequestList>(
      `/api/v1/projects/${projectKey}/tasks/${taskNum}/pull_requests`,
      { method: "GET" },
      "Failed to load pull requests"
    );
  }

  function unlinkTaskPullRequest(projectKey: string, taskNum: number, id: string) {
    return request<void>(
      `/api/v1/projects/${projectKey}/tasks/${taskNum}/pull_requests/${id}`,
      { method: "DELETE" },
      "Failed to unlink pull request"
    );
  }

  function restoreTaskPullRequest(projectKey: string, taskNum: number, id: string) {
    return request<void>(
      `/api/v1/projects/${projectKey}/tasks/${taskNum}/pull_requests/${id}/restore`,
      { method: "POST" },
      "Failed to restore pull request"
    );
  }

  function listTaskLinks(projectKey: string, taskNum: number) {
    return request<TaskLink[]>(
      `/api/v1/projects/${projectKey}/tasks/${taskNum}/links`,
      { method: "GET" },
      "Failed to load links"
    );
  }

  function addTaskLink(projectKey: string, taskNum: number, url: string, title: string) {
    return request<TaskLink>(
      `/api/v1/projects/${projectKey}/tasks/${taskNum}/links`,
      { method: "POST", body: JSON.stringify({ url, title }) },
      "Failed to add link"
    );
  }

  function removeTaskLink(projectKey: string, taskNum: number, linkId: string) {
    return request<void>(
      `/api/v1/projects/${projectKey}/tasks/${taskNum}/links/${linkId}`,
      { method: "DELETE" },
      "Failed to remove link"
    );
  }

  return {
    listConnections,
    createConnection,
    updateConnection,
    rotateSecret,
    deleteConnection,
    getProjectGitSettings,
    updateProjectGitSettings,
    listTaskPullRequests,
    unlinkTaskPullRequest,
    restoreTaskPullRequest,
    listTaskLinks,
    addTaskLink,
    removeTaskLink,
  };
}
