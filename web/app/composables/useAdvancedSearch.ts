import type { AdvancedSearchResponse } from "~/types";

const OPERATOR_NAMES: Record<string, string> = {
  project: "project",
  workspace: "workspace",
  state: "state",
  status: "state",
  is: "is",
  has: "has",
  assignee: "assignee",
  creator: "creator",
  author: "creator",
  commenter: "commenter",
  label: "label",
  priority: "priority",
  created: "created",
  updated: "updated",
};

/** Splits on whitespace outside double quotes, mirroring the server's tokenizer. */
export function tokenizeSearch(q: string): string[] {
  const tokens: string[] = [];
  let current = "";
  let inQuote = false;
  for (const ch of q) {
    if (ch === '"') {
      inQuote = !inQuote;
      current += ch;
    } else if (/\s/.test(ch) && !inQuote) {
      if (current) tokens.push(current);
      current = "";
    } else {
      current += ch;
    }
  }
  if (current) tokens.push(current);
  return tokens;
}

/** Returns the operator name a token sets (only plain `name:value`, not negated), or null. */
export function tokenOperator(token: string): { name: string; value: string } | null {
  const m = /^([A-Za-z]+)(?::|(?=[<>]))(.+)$/.exec(token);
  if (!m) return null;
  const name = OPERATOR_NAMES[m[1]!.toLowerCase()];
  if (!name) return null;
  const raw = m[2]!;
  if (!token.slice(m[1]!.length).startsWith(":") && name !== "created" && name !== "updated") return null;
  return { name, value: raw.replace(/^"|"$/g, "") };
}

export function getOperator(q: string, name: string): string | null {
  for (const tok of tokenizeSearch(q)) {
    const op = tokenOperator(tok);
    if (op?.name === name) return op.value;
  }
  return null;
}

/** Replaces every plain `name:` token in q with `name:value`, or removes them when value is null. */
export function setOperator(q: string, name: string, value: string | null): string {
  const kept = tokenizeSearch(q).filter((tok) => tokenOperator(tok)?.name !== name);
  if (value) {
    const v = /\s/.test(value) ? `"${value}"` : value;
    kept.unshift(`${name}:${v}`);
  }
  return kept.join(" ");
}

export function useAdvancedSearch() {
  const { getAuthHeader } = useAuth();
  const result = ref<AdvancedSearchResponse | null>(null);
  const loading = ref(false);
  const error = ref<string | null>(null);
  let controller: AbortController | null = null;

  async function run(q: string, type: "tasks" | "pages", page: number, perPage = 20) {
    controller?.abort();
    const trimmed = q.trim();
    if (!trimmed) {
      result.value = null;
      error.value = null;
      loading.value = false;
      return;
    }
    const current = new AbortController();
    controller = current;
    loading.value = true;
    error.value = null;
    try {
      const params = new URLSearchParams({ q: trimmed, type, page: String(page), per_page: String(perPage) });
      const response = await fetch(`/api/v1/search/advanced?${params}`, {
        headers: getAuthHeader(),
        signal: current.signal,
      });
      const data = await response.json();
      if (controller !== current) return;
      if (!response.ok) {
        result.value = null;
        error.value = data?.message || "Search failed";
        return;
      }
      result.value = data as AdvancedSearchResponse;
    } catch (err) {
      if ((err as Error)?.name !== "AbortError" && controller === current) {
        error.value = "Network error";
      }
    } finally {
      if (controller === current) {
        loading.value = false;
        controller = null;
      }
    }
  }

  return { result, loading, error, run };
}
