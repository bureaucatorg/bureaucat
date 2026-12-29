import type { CommentAnchor, CommentChange, CommentsAdapter, CommentThread, InkspaceInstance } from "@inkspace/core";
import type { ActivityVia } from "~/types";

interface CanvasMessageResponse {
  id: string;
  author_id: string;
  username: string;
  first_name: string;
  last_name: string;
  body: string;
  via: ActivityVia;
  created_at: string;
  edited_at: string | null;
}

interface CanvasThreadResponse {
  id: string;
  anchor: CommentAnchor;
  resolved: boolean;
  created_at: string;
  messages: CanvasMessageResponse[];
}

const POLL_MS = 15000;
const REV_FIELD = "commentsRev";
const VIA_LABELS: Partial<Record<ActivityVia, string>> = {
  assistant: "via assistant",
  mcp: "via MCP",
  pat: "via API",
};

function authorName(m: CanvasMessageResponse): string {
  const name = `${m.first_name} ${m.last_name}`.trim() || m.username;
  const via = VIA_LABELS[m.via];
  return via ? `${name} (${via})` : name;
}

function toThread(t: CanvasThreadResponse): CommentThread {
  return {
    id: t.id,
    anchor: t.anchor,
    resolved: t.resolved,
    createdAt: Date.parse(t.created_at),
    messages: t.messages.map((m) => ({
      id: m.id,
      authorId: m.author_id,
      authorName: authorName(m),
      body: m.body,
      createdAt: Date.parse(m.created_at),
      editedAt: m.edited_at ? Date.parse(m.edited_at) : null,
    })),
  };
}

// Keeps canvas comments in Bureaucat's database, where the server sets the author.
export function useCanvasComments(projectKey: string, pageNum: number) {
  const { getAuthHeader, user } = useAuth();
  const { currentProject } = useProjects();
  const base = `/api/v1/projects/${projectKey}/pages/${pageNum}/comments`;

  let deliver: ((threads: CommentThread[]) => void) | null = null;
  let announce: (() => void) | null = null;
  let writing = 0;
  let version = 0;
  let stale = false;
  let lastDelivered = "";

  async function request<T>(method: string, path = "", body?: unknown): Promise<T | undefined> {
    const response = await fetch(base + path, {
      method,
      headers: { "Content-Type": "application/json", ...getAuthHeader() },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (!response.ok) {
      const error = await response.json().catch(() => ({}));
      throw new Error(error.message || "request failed");
    }
    return response.status === 204 ? undefined : response.json();
  }

  async function list(): Promise<CommentThread[]> {
    return ((await request<CanvasThreadResponse[]>("GET")) ?? []).map(toThread);
  }

  // A list fetched around one of our own writes could undo it on screen, so it is dropped and retried.
  async function refresh() {
    if (!deliver) return;
    if (writing) {
      stale = true;
      return;
    }
    const started = version;
    try {
      const threads = await list();
      if (started !== version) return void refresh();
      const key = JSON.stringify(threads);
      if (key === lastDelivered) return;
      lastDelivered = key;
      deliver?.(threads);
    } catch {
      // The next poll tries again.
    }
  }

  async function write(method: string, path: string, body?: unknown): Promise<CommentThread | undefined> {
    writing++;
    version++;
    try {
      const thread = await request<CanvasThreadResponse>(method, path, body);
      announce?.();
      return thread && toThread(thread);
    } finally {
      writing--;
      version++;
      lastDelivered = "";
      if (!writing && stale) {
        stale = false;
        void refresh();
      }
    }
  }

  function applyChange(threadId: string, change: CommentChange) {
    const path = `/${threadId}`;
    switch (change.kind) {
      case "reply":
        return write("POST", `${path}/messages`, { id: change.message.id, body: change.message.body });
      case "edit":
        return write("PATCH", `${path}/messages/${change.messageId}`, { body: change.body });
      case "delete-message":
        return write("DELETE", `${path}/messages/${change.messageId}`);
      case "resolve":
        return write("PATCH", path, { resolved: change.resolved });
      case "move":
        return write("PATCH", path, { anchor: change.anchor });
    }
  }

  const adapter: CommentsAdapter = {
    list: async () => {
      const threads = await list();
      lastDelivered = JSON.stringify(threads);
      return threads;
    },
    create: async (thread) =>
      (await write("POST", "", {
        id: thread.id,
        message_id: thread.messages[0]?.id,
        anchor: thread.anchor,
        body: thread.messages[0]?.body,
      })) as CommentThread,
    update: async (thread, change) => (await applyChange(thread.id, change)) as CommentThread,
    delete: async (threadId) => {
      await write("DELETE", `/${threadId}`);
    },
    // Only hides buttons the server would refuse anyway.
    canDelete: (thread, message) =>
      currentProject.value?.role === "admin" ||
      (message ? [message] : thread.messages).every((m) => m.authorId === user.value?.id),
    subscribe(onThreads) {
      deliver = onThreads;
      const timer = setInterval(() => {
        if (document.visibilityState === "visible") void refresh();
      }, POLL_MS);
      return () => {
        clearInterval(timer);
        deliver = null;
      };
    },
  };

  // Tells other people on the canvas to refetch comments, through presence. It carries no content,
  // so the worst a forged signal can do is cause a refetch.
  function connect(instance: InkspaceInstance): () => void {
    const { awareness } = instance.editor;
    const seen = new Map<number, unknown>();
    let rev = 0;
    announce = () => awareness.setLocalStateField(REV_FIELD, ++rev);
    const onChange = () => {
      let changed = false;
      for (const [client, state] of awareness.getStates()) {
        const theirs = state[REV_FIELD];
        if (client === awareness.clientID || theirs === undefined || seen.get(client) === theirs) continue;
        seen.set(client, theirs);
        changed = true;
      }
      if (changed) void refresh();
    };
    awareness.on("change", onChange);
    return () => {
      awareness.off("change", onChange);
      announce = null;
    };
  }

  return { adapter, connect, refresh };
}
