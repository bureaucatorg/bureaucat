import type { SharedField, SharedFieldDefinition } from "~/types";

type Result<T> = { success: boolean; data?: T; error?: string };

export function useSharedFields() {
  const { getAuthHeader } = useAuth();

  async function request<T>(url: string, init: RequestInit, fallback: string): Promise<Result<T>> {
    try {
      const response = await fetch(url, {
        ...init,
        headers: { "Content-Type": "application/json", ...getAuthHeader() },
        credentials: "include",
      });
      if (!response.ok) {
        const error = await response.json().catch(() => ({}));
        return { success: false, error: error.message || fallback };
      }
      return { success: true, data: (await response.json()) as T };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  const baseURL = (workspaceKey: string) => `/api/v1/workspaces/${workspaceKey}/shared_fields`;

  function listSharedFields(workspaceKey: string) {
    return request<SharedField[]>(baseURL(workspaceKey), { method: "GET" }, "Failed to load shared fields");
  }

  function saveSharedField(workspaceKey: string, id: string | null, data: SharedFieldDefinition) {
    return request<SharedField>(
      id ? `${baseURL(workspaceKey)}/${id}` : baseURL(workspaceKey),
      { method: id ? "PUT" : "POST", body: JSON.stringify(data) },
      "Failed to save shared field"
    );
  }

  function deleteSharedField(workspaceKey: string, id: string) {
    return request<unknown>(`${baseURL(workspaceKey)}/${id}`, { method: "DELETE" }, "Failed to delete shared field");
  }

  return { listSharedFields, saveSharedField, deleteSharedField };
}
