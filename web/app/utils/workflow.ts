import type { ProjectState, Workflow, WorkflowTaskRef, WorkflowTransitionConfig } from "~/types";

function isActive(wf: Workflow | undefined): wf is Workflow {
  return !!wf && wf.enabled;
}

// Mirrors internal/workflow.CheckTransition. Unknown assignees count as allowed;
// the server stays authoritative.
export function canUseTransition(t: WorkflowTransitionConfig, task: WorkflowTaskRef, userId?: string) {
  if (t.is_auto) return false;
  if (t.mover_ids.length === 0 && !t.allow_assignees && !t.allow_creator) return true;
  if (userId && t.mover_ids.includes(userId)) return true;
  if (t.allow_creator && userId && task.created_by === userId) return true;
  if (t.allow_assignees) {
    if (!task.assignees) return true;
    return !!userId && task.assignees.some((a) => a.user_id === userId);
  }
  return false;
}

// Target states the user may move the task to, or null when unrestricted.
export function allowedTargetStateIds(
  wf: Workflow | undefined,
  task: WorkflowTaskRef,
  userId?: string
): Set<string> | null {
  if (!isActive(wf)) return null;
  const allowed = new Set<string>([task.state_id]);
  for (const t of wf.transitions) {
    if (t.from_state_id === task.state_id && canUseTransition(t, task, userId)) {
      allowed.add(t.to_state_id);
    }
  }
  return allowed;
}

// States a new task may start in, or null when unrestricted.
export function entryStateIds(wf: Workflow | undefined): Set<string> | null {
  if (!isActive(wf)) return null;
  return new Set(wf.states.filter((s) => s.is_entry).map((s) => s.state_id));
}

export interface WorkflowBoardOrder {
  reachable: string[];
  autoOnly: Set<string>;
}

// Board column order: longest path from an entry state, back edges ignored, closed states last.
// `states` must already be in fallback order, which breaks ties.
export function workflowBoardOrder(wf: Workflow | undefined, states: ProjectState[]): WorkflowBoardOrder | null {
  if (!isActive(wf)) return null;
  const idx = new Map(states.map((s, i) => [s.id, i]));
  const out = new Map<string, string[]>();
  const incoming = new Map<string, WorkflowTransitionConfig[]>();
  for (const t of wf.transitions) {
    if (!idx.has(t.from_state_id) || !idx.has(t.to_state_id)) continue;
    out.set(t.from_state_id, [...(out.get(t.from_state_id) ?? []), t.to_state_id]);
    incoming.set(t.to_state_id, [...(incoming.get(t.to_state_id) ?? []), t]);
  }
  for (const list of out.values()) list.sort((a, b) => idx.get(a)! - idx.get(b)!);

  const entries = wf.states
    .filter((s) => s.is_entry && idx.has(s.state_id))
    .map((s) => s.state_id)
    .sort((a, b) => idx.get(a)! - idx.get(b)!);

  const visited = new Set<string>();
  const onStack = new Set<string>();
  const forward = new Map<string, string[]>();
  const postOrder: string[] = [];
  const visit = (v: string) => {
    visited.add(v);
    onStack.add(v);
    for (const w of out.get(v) ?? []) {
      if (onStack.has(w)) continue;
      forward.set(v, [...(forward.get(v) ?? []), w]);
      if (!visited.has(w)) visit(w);
    }
    onStack.delete(v);
    postOrder.push(v);
  };
  for (const e of entries) if (!visited.has(e)) visit(e);

  const rank = new Map<string, number>(postOrder.map((v) => [v, 0]));
  for (const u of [...postOrder].reverse()) {
    for (const w of forward.get(u) ?? []) rank.set(w, Math.max(rank.get(w)!, rank.get(u)! + 1));
  }

  const closed = (id: string) => {
    const t = states[idx.get(id)!]!.state_type;
    return t === "completed" || t === "cancelled" ? 1 : 0;
  };
  const reachable = postOrder.sort(
    (a, b) => closed(a) - closed(b) || rank.get(a)! - rank.get(b)! || idx.get(a)! - idx.get(b)!
  );

  const entrySet = new Set(entries);
  const autoOnly = new Set<string>();
  for (const [id, ts] of incoming) {
    if (!entrySet.has(id) && ts.every((t) => t.is_auto)) autoOnly.add(id);
  }
  return { reachable, autoOnly };
}
