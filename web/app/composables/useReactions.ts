import type { MaybeRefOrGetter } from "vue";
import type { ReactionSummary, TaskReactions } from "~/types";

interface TaskReactionState {
  data: TaskReactions;
  pending?: Promise<void>;
}

const cache = reactive(new Map<string, TaskReactionState>());

export function useReactions(projectKey: MaybeRefOrGetter<string>, taskNum: MaybeRefOrGetter<number>) {
  const { getAuthHeader } = useAuth();

  const key = computed(() => `${toValue(projectKey)}#${toValue(taskNum)}`);
  const base = computed(() => `/api/v1/projects/${toValue(projectKey)}/tasks/${toValue(taskNum)}`);

  function entry(): TaskReactionState {
    if (!cache.has(key.value)) cache.set(key.value, { data: { task: [], comments: {} } });
    return cache.get(key.value)!;
  }

  async function load(force = false) {
    const e = entry();
    if (e.pending && !force) return e.pending;
    e.pending = (async () => {
      try {
        const res = await fetch(`${base.value}/reactions`, { headers: getAuthHeader() });
        if (res.ok) e.data = await res.json();
      } catch {
        // Reactions are non-essential; leave the previous state.
      }
    })();
    return e.pending;
  }

  function reactionsFor(commentId?: string): ReactionSummary[] {
    const data = cache.get(key.value)?.data;
    if (!data) return [];
    return commentId ? (data.comments[commentId] ?? []) : data.task;
  }

  async function toggle(emoji: string, commentId?: string): Promise<{ success: boolean; error?: string }> {
    const target = commentId ? `${base.value}/comments/${commentId}/reactions` : `${base.value}/reactions`;
    const remove = reactionsFor(commentId).some((r) => r.emoji === emoji && r.reacted);
    try {
      const res = remove
        ? await fetch(`${target}?emoji=${encodeURIComponent(emoji)}`, { method: "DELETE", headers: getAuthHeader() })
        : await fetch(target, {
            method: "POST",
            headers: { "Content-Type": "application/json", ...getAuthHeader() },
            body: JSON.stringify({ emoji }),
          });
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        return { success: false, error: err.message || "Failed to update reaction" };
      }
      const summary: ReactionSummary[] = await res.json();
      const e = entry();
      if (commentId) e.data.comments[commentId] = summary;
      else e.data.task = summary;
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  return { load, reactionsFor, toggle };
}
