export type PATLevel = "none" | "read" | "write";
export type PATProjectAccess = "all" | "selected";

export const PAT_CATEGORIES = [
  { key: "tasks", perProject: true, label: "Tasks", description: "Tasks, comments, attachments, subtasks, blockers, reactions, activity" },
  { key: "pages", perProject: true, label: "Pages", description: "Project pages" },
  { key: "cycles", perProject: true, label: "Cycles", description: "Cycles and their tasks" },
  { key: "modules", perProject: true, label: "Modules", description: "Modules, their tasks and members" },
  { key: "views", perProject: true, label: "Views", description: "Saved views" },
  { key: "project_settings", perProject: true, label: "Project settings", description: "Members, states, labels, templates, workflow, project edits" },
  { key: "projects", perProject: false, label: "Projects", description: "List, view and create projects" },
  { key: "workspaces", perProject: false, label: "Workspaces", description: "Workspaces and their members" },
  { key: "uploads", perProject: false, label: "Uploads", description: "Upload and download files" },
  { key: "notifications", perProject: false, label: "Notifications", description: "Inbox and notification settings" },
  { key: "profile", perProject: false, label: "Profile", description: "User profiles, releases, feedback. Every token can read who it belongs to." },
] as const;

export type PATCategory = (typeof PAT_CATEGORIES)[number]["key"];
export type PATPermissions = Record<PATCategory, PATLevel>;

export const PAT_PROJECT_CATEGORIES = PAT_CATEGORIES.filter((c) => c.perProject);
export const PAT_TOKEN_CATEGORIES = PAT_CATEGORIES.filter((c) => !c.perProject);
export type PATProjectPermissions = Partial<Record<PATCategory, PATLevel>>;

export interface PATProject {
  id: string;
  project_key: string;
  name: string;
  permissions?: PATProjectPermissions;
}

export interface PAToken {
  id: string;
  name: string;
  token?: string;
  permissions: PATPermissions;
  project_access: PATProjectAccess;
  projects: PATProject[];
  expires_at: string | null;
  last_used_at: string | null;
  created_at: string;
}

export interface PATGrant {
  permissions: PATPermissions;
  project_access: PATProjectAccess;
  project_ids: string[];
  project_permissions?: Record<string, PATProjectPermissions>;
}

interface PATokenListResponse {
  tokens: PAToken[];
  max_lifetime_days: number | null;
}

export function emptyPATPermissions(level: PATLevel = "none"): PATPermissions {
  return Object.fromEntries(PAT_CATEGORIES.map((c) => [c.key, level])) as PATPermissions;
}

export function usePAT() {
  const { getAuthHeader } = useAuth();

  async function request<T>(url: string, init: RequestInit, fallback: string): Promise<{ success: boolean; data?: T; error?: string }> {
    try {
      const res = await fetch(url, init);
      if (!res.ok) {
        const data = await res.json().catch(() => null);
        return { success: false, error: data?.message || fallback };
      }
      const data = await res.json().catch(() => undefined);
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  function listTokens() {
    return request<PATokenListResponse>("/api/v1/me/tokens", { headers: getAuthHeader() }, "Failed to fetch tokens");
  }

  // expiresAt is an RFC3339 time, or null for no expiration.
  function createToken(name: string, expiresAt: string | null, grant: PATGrant) {
    return request<PAToken>(
      "/api/v1/me/tokens",
      {
        method: "POST",
        headers: { ...getAuthHeader(), "Content-Type": "application/json" },
        body: JSON.stringify({ name, expires_at: expiresAt, ...grant }),
      },
      "Failed to create token",
    );
  }

  function updateToken(id: string, grant: PATGrant) {
    return request<PAToken>(
      `/api/v1/me/tokens/${id}`,
      {
        method: "PATCH",
        headers: { ...getAuthHeader(), "Content-Type": "application/json" },
        body: JSON.stringify(grant),
      },
      "Failed to update token",
    );
  }

  function deleteToken(id: string) {
    return request<unknown>(`/api/v1/me/tokens/${id}`, { method: "DELETE", headers: getAuthHeader() }, "Failed to delete token");
  }

  function listGrantableProjects(search: string) {
    const q = search ? `&search=${encodeURIComponent(search)}` : "";
    return request<{ projects: PATProject[] }>(`/api/v1/projects?per_page=50${q}`, { headers: getAuthHeader() }, "Failed to fetch projects");
  }

  return { listTokens, createToken, updateToken, deleteToken, listGrantableProjects };
}
