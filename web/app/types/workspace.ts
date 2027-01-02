export type WorkspaceRole = "member" | "admin";

export interface Workspace {
  id: string;
  workspace_key: string;
  name: string;
  description?: string;
  created_by: string;
  created_at: string;
  updated_at: string;
  // The current user's role; global admins always get "admin".
  role?: WorkspaceRole;
  // Only in lists; project_count covers the projects the user can open.
  member_count?: number;
  project_count?: number;
}

export interface PaginatedWorkspacesResponse {
  workspaces: Workspace[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
}

export interface WorkspaceMember {
  id: string;
  user_id: string;
  username: string;
  email: string;
  first_name: string;
  last_name: string;
  avatar_url?: string;
  role: WorkspaceRole;
  joined_at: string;
  deactivated?: boolean;
}

// A project membership that removing the user from the workspace deletes.
export interface WorkspaceMemberProject {
  project_key: string;
  name: string;
  role: string;
}

export interface CreateWorkspaceRequest {
  workspace_key: string;
  name: string;
  description?: string;
}

export interface UpdateWorkspaceRequest {
  name?: string;
  description?: string;
}

export interface AddWorkspaceMemberRequest {
  user_id: string;
  role?: WorkspaceRole;
}
