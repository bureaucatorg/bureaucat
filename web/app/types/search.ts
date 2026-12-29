import type { PageKind } from "./page";

export interface SnippetPart {
  text: string;
  match?: boolean;
}

export type SearchMatchSource = "key" | "title" | "description" | "comment" | "attachment";

export interface TaskSearchMatch {
  source: SearchMatchSource;
  /** Title matched only by similar spelling or a substring, not a whole word. */
  fuzzy?: boolean;
  title?: SnippetPart[];
  snippet?: SnippetPart[];
  comment_id?: string;
  comment_author?: string;
  filename?: string;
}

export interface SearchTaskHit {
  id: string;
  task_number: number;
  task_key: string;
  title: string;
  project_id: string;
  project_key: string;
  project_name: string;
  state_name: string;
  state_type: string;
  state_color: string;
  priority: number;
  parent?: { task_number: number; task_key: string; title: string };
  updated_at: string;
  match?: TaskSearchMatch;
}

export interface SearchPageHit {
  id: string;
  page_number: number;
  title: string;
  kind: PageKind;
  project_id: string;
  project_key: string;
  project_name: string;
  updated_at: string;
  snippet?: SnippetPart[];
  title_highlight?: SnippetPart[];
  fuzzy?: boolean;
}

export interface SearchOperator {
  name: string;
  value: string;
  negate?: boolean;
}

export interface AdvancedSearchResponse {
  type: "tasks" | "pages";
  query: { text: string; operators: SearchOperator[] };
  tasks: SearchTaskHit[];
  pages: SearchPageHit[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
}

export function taskHitHref(hit: { project_key: string; task_number: number; match?: TaskSearchMatch }): string {
  const base = `/projects/${hit.project_key}/tasks/${hit.task_number}`;
  return hit.match?.comment_id ? `${base}#comment-${hit.match.comment_id}` : base;
}

/** Snippets worth showing under a title: the title itself already shows a title or key hit. */
export function hasBodySnippet(match?: TaskSearchMatch): match is TaskSearchMatch & { snippet: SnippetPart[] } {
  return !!match && match.source !== "title" && match.source !== "key" && !!match.snippet?.length;
}

export function taskMatchReason(match?: TaskSearchMatch): string | null {
  if (!match) return null;
  switch (match.source) {
    case "key":
      return "Task key";
    case "title":
      return match.fuzzy ? "Similar spelling in title" : "Title";
    case "description":
      return "Description";
    case "comment":
      return "Comment";
    case "attachment":
      return "Attachment name";
  }
  return null;
}

export function pageMatchReason(hit: SearchPageHit): string | null {
  if (hit.title_highlight?.length) return hit.fuzzy ? "Similar spelling in title" : "Title";
  if (hit.snippet?.length) return "Content";
  return null;
}
