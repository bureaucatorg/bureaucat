export type GitProvider = "github" | "gitlab" | "gitea" | "forgejo";
export type GitProjectScope = "all" | "only" | "except";
export type PullRequestState = "open" | "draft" | "merged" | "closed";

export const GIT_PROVIDER_LABELS: Record<GitProvider, string> = {
  github: "GitHub",
  gitlab: "GitLab",
  gitea: "Gitea",
  forgejo: "Forgejo",
};

export interface GitError {
  id: string;
  event?: string;
  message: string;
  task_id?: string;
  task_title?: string;
  project_key?: string;
  task_number?: number;
  created_at: string;
}

export interface GitConnection {
  id: string;
  provider: GitProvider;
  name: string;
  secret: string;
  has_signing_token: boolean;
  project_scope: GitProjectScope;
  project_ids: string[];
  last_delivery_at?: string;
  errors: GitError[];
  created_at: string;
}

export interface GitConnectionRequest {
  provider?: GitProvider;
  name?: string;
  project_scope?: GitProjectScope;
  project_ids?: string[];
  signing_token?: string;
}

export interface TaskPullRequest {
  id: string;
  provider: GitProvider;
  repo: string;
  number: number;
  title: string;
  url: string;
  source_branch: string;
  target_branch: string;
  state: PullRequestState;
  author?: string;
  updated_at: string;
  linked_at: string;
}

export interface TaskPullRequestList {
  connected: boolean;
  pull_requests: TaskPullRequest[];
  unlinked_pull_requests: TaskPullRequest[];
}

export interface TaskLink {
  id: string;
  url: string;
  title: string;
  created_at: string;
  pull_request?: {
    provider: GitProvider;
    repo: string;
    number: number;
    state: PullRequestState;
  };
}

export interface ProjectGitSettings {
  auto_close: boolean;
  close_state_id: string | null;
  errors: GitError[];
}
