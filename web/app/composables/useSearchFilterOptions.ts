import type { Component } from "vue";
import {
  FolderKanban,
  Building2,
  Tag,
  CircleDot,
  Paperclip,
  Users,
  User,
  MessageSquare,
  Bookmark,
  Flame,
  Calendar,
  Clock,
} from "lucide-vue-next";
import type { WorkspaceMember, PaginatedWorkspacesResponse, ProjectLabel } from "~/types";
import { tokenOperator } from "./useAdvancedSearch";

export interface SearchFilterOption {
  id: string;
  label: string;
  hint?: string;
}

export type SearchFilterKind = "options" | "project" | "workspace" | "people" | "label" | "date";

export interface SearchFilterField {
  name: string;
  label: string;
  icon: Component;
  kind: SearchFilterKind;
  options?: SearchFilterOption[];
  /** Placeholder for free-text values allowed besides the listed options. */
  freeText?: string;
  forPages?: boolean;
}

export const SEARCH_FILTER_FIELDS: SearchFilterField[] = [
  { name: "project", label: "Project", icon: FolderKanban, kind: "project", forPages: true },
  { name: "workspace", label: "Workspace", icon: Building2, kind: "workspace", forPages: true },
  {
    name: "state",
    label: "State",
    icon: CircleDot,
    kind: "options",
    freeText: "Or a state name, e.g. In Review",
    options: [
      { id: "open", label: "Open", hint: "backlog, unstarted, started" },
      { id: "closed", label: "Closed", hint: "completed, cancelled" },
      { id: "backlog", label: "Backlog" },
      { id: "unstarted", label: "Unstarted" },
      { id: "started", label: "Started" },
      { id: "completed", label: "Completed" },
      { id: "cancelled", label: "Cancelled" },
    ],
  },
  {
    name: "is",
    label: "Is",
    icon: Tag,
    kind: "options",
    options: [
      { id: "open", label: "Open" },
      { id: "closed", label: "Closed" },
      { id: "subtask", label: "Subtask" },
      { id: "parent", label: "Parent", hint: "has subtasks" },
      { id: "overdue", label: "Overdue" },
    ],
  },
  {
    name: "has",
    label: "Has",
    icon: Paperclip,
    kind: "options",
    options: [
      { id: "attachment", label: "Attachment" },
      { id: "comment", label: "Comment" },
      { id: "assignee", label: "Assignee" },
      { id: "label", label: "Label" },
      { id: "estimate", label: "Estimate" },
      { id: "due", label: "Due date" },
    ],
  },
  { name: "assignee", label: "Assignee", icon: Users, kind: "people" },
  { name: "creator", label: "Creator", icon: User, kind: "people", forPages: true },
  { name: "commenter", label: "Commenter", icon: MessageSquare, kind: "people" },
  { name: "label", label: "Label", icon: Bookmark, kind: "label", freeText: "Label name" },
  {
    name: "priority",
    label: "Priority",
    icon: Flame,
    kind: "options",
    options: [
      { id: "urgent", label: "Urgent" },
      { id: "high", label: "High" },
      { id: "medium", label: "Medium" },
      { id: "low", label: "Low" },
      { id: "none", label: "No priority" },
    ],
  },
  { name: "created", label: "Created", icon: Calendar, kind: "date", forPages: true },
  { name: "updated", label: "Updated", icon: Clock, kind: "date", forPages: true },
];

export const SEARCH_DATE_PRESETS: SearchFilterOption[] = [
  { id: "today", label: "Today" },
  { id: "yesterday", label: "Yesterday" },
  { id: "this_week", label: "This week" },
  { id: "last_week", label: "Last week" },
  { id: "this_month", label: "This month" },
  { id: "last_month", label: "Last month" },
  { id: "last_7_days", label: "Last 7 days" },
  { id: "last_30_days", label: "Last 30 days" },
  { id: "last_90_days", label: "Last 90 days" },
];

export function searchFilterFields(type: "tasks" | "pages"): SearchFilterField[] {
  return type === "pages" ? SEARCH_FILTER_FIELDS.filter((f) => f.forPages) : SEARCH_FILTER_FIELDS;
}

export function findSearchFilterField(name: string): SearchFilterField | undefined {
  const canonical = tokenOperator(`${name}:x`)?.name ?? name.toLowerCase();
  return SEARCH_FILTER_FIELDS.find((f) => f.name === canonical);
}

export function optionMatches(o: SearchFilterOption, q: string): boolean {
  const needle = q.toLowerCase();
  return [o.id, o.label, o.hint].some((v) => !!v && v.toLowerCase().includes(needle));
}

// Shared across the builder and the inline suggestions for the page's lifetime.
const projectsCache = ref<SearchFilterOption[] | null>(null);
const workspacesCache = ref<SearchFilterOption[] | null>(null);
const peopleCache = ref<SearchFilterOption[] | null>(null);
const labelsCache = new Map<string, string[]>();

export function useSearchFilterOptions() {
  const { getAuthHeader } = useAuth();

  async function fetchJSON<T>(url: string): Promise<T | null> {
    try {
      const res = await fetch(url, { headers: getAuthHeader() });
      return res.ok ? ((await res.json()) as T) : null;
    } catch {
      return null;
    }
  }

  async function projects(): Promise<SearchFilterOption[]> {
    if (!projectsCache.value) {
      const data = await fetchJSON<{ projects?: { project_key: string; name: string }[] }>("/api/v1/projects?per_page=100");
      projectsCache.value = (data?.projects ?? []).map((p) => ({ id: p.project_key, label: p.name, hint: p.project_key }));
    }
    return projectsCache.value;
  }

  async function workspaces(): Promise<SearchFilterOption[]> {
    if (!workspacesCache.value) {
      const data = await fetchJSON<PaginatedWorkspacesResponse>("/api/v1/workspaces?page=1&per_page=100");
      workspacesCache.value = (data?.workspaces ?? []).map((w) => ({ id: w.workspace_key, label: w.name, hint: w.workspace_key }));
    }
    return workspacesCache.value;
  }

  async function people(): Promise<SearchFilterOption[]> {
    if (!peopleCache.value) {
      const lists = await Promise.all(
        (await workspaces()).map((w) => fetchJSON<WorkspaceMember[]>(`/api/v1/workspaces/${w.id}/members`)),
      );
      const seen = new Map<string, SearchFilterOption>();
      for (const m of lists.flat()) {
        if (m && !seen.has(m.username)) {
          seen.set(m.username, { id: m.username, label: `${m.first_name} ${m.last_name}`.trim() || m.username, hint: m.username });
        }
      }
      peopleCache.value = [...seen.values()].sort((a, b) => a.label.localeCompare(b.label));
    }
    return peopleCache.value;
  }

  async function labels(projectKeys: string[]): Promise<SearchFilterOption[]> {
    await Promise.all(
      projectKeys
        .filter((k) => !labelsCache.has(k))
        .map(async (k) => {
          const list = await fetchJSON<ProjectLabel[]>(`/api/v1/projects/${k}/labels`);
          labelsCache.set(k, (list ?? []).map((l) => l.name));
        }),
    );
    const names = new Set(projectKeys.flatMap((k) => labelsCache.get(k) ?? []));
    return [...names].sort().map((n) => ({ id: n, label: n }));
  }

  /** Values offered for a field; labels come from the projects already in the query. */
  async function optionsFor(field: SearchFilterField, selectedProjects: string[]): Promise<SearchFilterOption[]> {
    switch (field.kind) {
      case "options":
        return field.options ?? [];
      case "project":
        return projects();
      case "workspace":
        return workspaces();
      case "people": {
        const extra: SearchFilterOption[] = [{ id: "me", label: "Me" }];
        if (field.name === "assignee") extra.push({ id: "none", label: "No one", hint: "unassigned" });
        return [...extra, ...(await people())];
      }
      case "label":
        return labels(selectedProjects);
      case "date":
        return SEARCH_DATE_PRESETS;
    }
  }

  return { projects, optionsFor };
}
