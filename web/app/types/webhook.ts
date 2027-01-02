export type WebhookProjectScope = "all" | "only" | "except";
export type WebhookDeliveryStatus = "pending" | "succeeded" | "failed";

export const WEBHOOK_EVENTS: { value: string; label: string; hint: string }[] = [
  { value: "task.created", label: "Task created", hint: "Includes its first assignees and labels" },
  { value: "task.updated", label: "Task updated", hint: "Title, description, template fields, priority, estimate, dates, assignees, labels" },
  { value: "task.state_changed", label: "Task state changed", hint: "By hand, by a workflow or by git auto-close" },
  { value: "task.deleted", label: "Task deleted", hint: "Sent for each subtask too" },
  { value: "task.moved", label: "Task moved", hint: "To another project; the key changes" },
  { value: "comment.created", label: "Comment created", hint: "" },
  { value: "comment.updated", label: "Comment updated", hint: "" },
  { value: "comment.deleted", label: "Comment deleted", hint: "" },
  { value: "blocker.added", label: "Blocker added", hint: "Sent for both linked tasks" },
  { value: "blocker.removed", label: "Blocker removed", hint: "Sent for both linked tasks" },
  { value: "link.added", label: "Link added", hint: "" },
  { value: "link.removed", label: "Link removed", hint: "" },
  { value: "pull_request.linked", label: "Pull request linked", hint: "By a git webhook or restored by hand" },
  { value: "pull_request.unlinked", label: "Pull request unlinked", hint: "By a git webhook or by hand" },
  { value: "pull_request.state_changed", label: "Pull request state changed", hint: "Merged, closed or reopened" },
];

export interface Webhook {
  id: string;
  name: string;
  url: string;
  events: string[];
  project_scope: WebhookProjectScope;
  project_ids: string[];
  enabled: boolean;
  disabled_reason?: string;
  failing_since?: string;
  // Only present right after the secret was generated.
  secret?: string;
  created_at: string;
}

export interface WebhookRequest {
  name?: string;
  url?: string;
  events?: string[];
  project_scope?: WebhookProjectScope;
  project_ids?: string[];
  enabled?: boolean;
}

export interface WebhookTestResult {
  status_code?: number;
  duration_ms: number;
  error?: string;
}

export interface WebhookDelivery {
  id: string;
  event_id: string;
  event_type: string;
  task_key: string;
  status: WebhookDeliveryStatus;
  attempts: number;
  next_attempt_at?: string;
  last_status_code?: number;
  last_error?: string;
  last_duration_ms?: number;
  created_at: string;
}

export interface WebhookDeliveryPage {
  deliveries: WebhookDelivery[];
  total: number;
  page: number;
  per_page: number;
}

export interface WebhookSettings {
  allow_http: boolean;
  allowed_internal_cidrs: string[];
}
