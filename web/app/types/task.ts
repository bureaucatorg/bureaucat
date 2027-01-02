import type { TemplateField, TemplateFieldValue } from "./project";
import type { TaskSearchMatch } from "./search";

export interface Task {
  id: string;
  project_key: string;
  task_number: number;
  task_id: string; // e.g., "DEVOP-123"
  title: string;
  description?: string;
  state_id: string;
  state_name: string;
  state_type: string;
  state_color: string;
  priority: number;
  estimate?: number | null;
  start_date?: string;
  due_date?: string;
  created_by: string;
  creator_username: string;
  creator_first_name: string;
  creator_last_name: string;
  creator_avatar_url?: string;
  assignees?: TaskAssignee[];
  labels?: TaskLabel[];
  comment_count: number;
  parent_task_id?: string;
  parent_task_number?: number;
  parent_task_title?: string;
  parent_project_key?: string;
  // Set instead of the parent fields when the viewer can't open the parent's project.
  parent_hidden?: boolean;
  subtask_count?: number;
  cycle_id?: string;
  cycle_title?: string;
  modules?: TaskModule[];
  followers?: TaskFollower[];
  search_match?: TaskSearchMatch;
  // Only on single tasks created from a template, not in lists.
  template?: TaskTemplateAnswers;
  created_at: string;
  updated_at: string;
}

export interface TaskTemplateAnswers {
  // Null once the template is deleted.
  id: string | null;
  name: string;
  guidance?: string;
  fields: TemplateField[];
  values: Record<string, TemplateFieldValue>;
  // The answers as shown above the description.
  html: string;
}

export interface Subtask {
  id: string;
  project_key: string;
  task_number: number;
  task_id: string; // e.g., "DEVOP-123"
  title: string;
  state_id: string;
  state_name: string;
  state_type: string;
  state_color: string;
  priority: number;
  created_by: string;
  creator_first_name: string;
  creator_last_name: string;
  creator_avatar_url?: string;
  assignees?: TaskAssignee[];
}

// A task offered in the "attach existing" pickers for subtasks and blockers.
export interface SubtaskCandidate extends Subtask {
  // Set when the task is already a subtask elsewhere; attaching re-parents it.
  parent_task_id?: string; // e.g. "DEVOP-816"
  parent_title?: string;
  // Set instead of the two above when the viewer can't open that parent's project.
  parent_hidden?: boolean;
}

export type BlockerRelation = "blocked_by" | "blocking";

// Tasks on either side of this task's blocker links, shaped like subtasks.
export interface TaskBlockers {
  blocked_by: Subtask[];
  blocking: Subtask[];
  // Linked tasks in projects the viewer can't open.
  blocked_by_hidden: number;
  blocking_hidden: number;
}

export interface PaginatedTasksResponse {
  tasks: Task[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
}

export interface MoveTaskResult {
  task_number: number;
  success: boolean;
  new_task_id?: string;
  new_task_number?: number;
  error?: string;
}

export interface MoveTasksResponse {
  moved: number;
  failed: number;
  results: MoveTaskResult[];
}

export interface DeleteTaskResult {
  task_number: number;
  success: boolean;
  error?: string;
}

export interface DeleteTasksResponse {
  deleted: number;
  failed: number;
  results: DeleteTaskResult[];
}

export interface TaskAssignee {
  id: string;
  user_id: string;
  username: string;
  email: string;
  first_name: string;
  last_name: string;
  avatar_url?: string;
}

export interface TaskFollower {
  user_id: string;
  username: string;
  first_name: string;
  last_name: string;
  avatar_url?: string;
}

export interface TaskLabel {
  id: string;
  name: string;
  color: string;
}

// A module a task belongs to. Tasks can be in several modules at once.
export interface TaskModule {
  id: string;
  title: string;
}

export interface CreateTaskRequest {
  title: string;
  description?: string;
  state_id?: string;
  priority?: number;
  estimate?: number | null;
  start_date?: string;
  due_date?: string;
  assignees?: string[];
  labels?: string[];
  // When set, creates this task as a subtask of the given (project-local)
  // parent task number. One level of nesting only.
  parent_task_number?: number;
  template_id?: string;
  fields?: Record<string, string | number | string[]>;
}

export interface UpdateTaskRequest {
  title?: string;
  description?: string;
  state_id?: string;
  priority?: number;
  // Use `null` to clear; omit to leave unchanged.
  estimate?: number | null;
  start_date?: string | null;
  due_date?: string | null;
  // Template answers to change; `null` clears one, omitted keys stay.
  fields?: Record<string, string | number | string[] | null>;
}

/** @deprecated — retained so legacy URL migration can parse old bookmarks. */
export interface TaskFilters {
  state_id?: string;
  state_type?: string;
  created_by?: string;
  assigned_to?: string;
  priority?: number;
  q?: string;
  from_date?: string;
  to_date?: string;
}

// ================ FilterTree DSL ================
// Every child is a single Predicate. All predicates are joined with AND;
// the DSL has no OR opcode. `search` is a special internal field emitted
// by the search box and matches title+description in one SQL predicate.

export type FilterField =
  | "search"
  | "title"
  | "description"
  | "state"
  | "state_type"
  | "priority"
  | "estimate"
  | "assignees"
  | "created_by"
  | "labels"
  | "start_date"
  | "due_date"
  | "created_at"
  | "updated_at"
  | "comment_count"
  | "attachments"
  | "comment_attachments";

export type FilterOp =
  | "contains"
  | "not_contains"
  | "is"
  | "is_not"
  | "in"
  | "not_in"
  | "has_any"
  | "has_all"
  | "has_none"
  | "is_empty"
  | "is_set"
  | "before"
  | "after"
  | "between"
  | "overdue"
  | "is_me"
  | "is_not_me"
  | "eq"
  | "ne"
  | "gt"
  | "gte"
  | "lt"
  | "lte";

/**
 * FilterValue is a generic JSON value whose shape depends on the (field, op).
 * - Text ops: string
 * - Number ops: number
 * - *in / has_*: string[] (UUIDs) or number[] (ints)
 * - between: { from: string; to: string } where strings are ISO dates or relative keywords
 * - before / after: string (ISO date or relative keyword)
 * - is_me / is_not_me / is_empty / is_set / overdue: no value (omit or undefined)
 *
 * The literal string "@me" in any id-array means "the currently-signed-in user".
 */
export type FilterValue =
  | string
  | number
  | string[]
  | number[]
  | { from: string; to: string };

export interface Predicate {
  field: FilterField;
  op: FilterOp;
  value?: FilterValue;
}

export interface FilterNode {
  predicate?: Predicate;
}

export interface FilterTree {
  children: FilterNode[];
}

// ================ View grouping and sorting ================

export type ViewGroupBy =
  | "state"
  | "state_type"
  | "priority"
  | "assignee"
  | "label"
  | "due_bucket"
  | "start_bucket"
  | "created_bucket"
  | "updated_bucket";

export type SortKey =
  | "status"
  | "created_at"
  | "updated_at"
  | "priority"
  | "estimate"
  | "due_date"
  | "start_date"
  | "title";

export type SortDir = "asc" | "desc";

// Relative date keywords accepted by date predicates. Evaluated server-side.
export const RELATIVE_DATE_KEYWORDS = [
  "today",
  "yesterday",
  "tomorrow",
  "this_week",
  "last_week",
  "next_week",
  "this_month",
  "last_month",
  "next_month",
  "last_7_days",
  "last_30_days",
  "last_90_days",
] as const;

export type RelativeDateKeyword = (typeof RELATIVE_DATE_KEYWORDS)[number];

export const PRIORITY_LABELS: Record<number, { label: string; color: string }> = {
  0: { label: "No priority", color: "#6B7280" },
  1: { label: "Low", color: "#3B82F6" },
  2: { label: "Medium", color: "#EAB308" },
  3: { label: "High", color: "#F97316" },
  4: { label: "Urgent", color: "#EF4444" },
};

export const ESTIMATE_MAX = 999;
export const ESTIMATE_PRESETS = [0, 1, 2, 3, 5, 8, 13, 21] as const;

export function formatEstimate(n: number): string {
  return n === 1 ? "1 point" : `${n} points`;
}

// Parses an estimate input: null when blank, undefined when invalid.
export function parseEstimateInput(v: string | number | null | undefined): number | null | undefined {
  const raw = String(v ?? "").trim();
  if (raw === "") return null;
  if (!/^\d+$/.test(raw)) return undefined;
  const n = Number(raw);
  return n <= ESTIMATE_MAX ? n : undefined;
}

export const STATE_TYPE_COLORS: Record<string, string> = {
  backlog: "#6B7280",
  unstarted: "#3B82F6",
  started: "#10B981",
  completed: "#22C55E",
  cancelled: "#9CA3AF",
};
