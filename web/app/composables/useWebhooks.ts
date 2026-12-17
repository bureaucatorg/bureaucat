import type {
  Webhook,
  WebhookDeliveryPage,
  WebhookRequest,
  WebhookSettings,
  WebhookTestResult,
} from "~/types";

type Result<T> = { success: boolean; data?: T; error?: string };

export function useWebhooks() {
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
      if (response.status === 204) return { success: true };
      return { success: true, data: (await response.json()) as T };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  const baseURL = (workspaceKey: string) => `/api/v1/workspaces/${workspaceKey}/webhooks`;

  function listWebhooks(workspaceKey: string) {
    return request<Webhook[]>(baseURL(workspaceKey), { method: "GET" }, "Failed to load webhooks");
  }

  function createWebhook(workspaceKey: string, data: WebhookRequest) {
    return request<Webhook>(
      baseURL(workspaceKey),
      { method: "POST", body: JSON.stringify(data) },
      "Failed to create webhook"
    );
  }

  function updateWebhook(workspaceKey: string, id: string, data: WebhookRequest) {
    return request<Webhook>(
      `${baseURL(workspaceKey)}/${id}`,
      { method: "PATCH", body: JSON.stringify(data) },
      "Failed to update webhook"
    );
  }

  function deleteWebhook(workspaceKey: string, id: string) {
    return request<void>(`${baseURL(workspaceKey)}/${id}`, { method: "DELETE" }, "Failed to delete webhook");
  }

  function rotateWebhookSecret(workspaceKey: string, id: string) {
    return request<Webhook>(`${baseURL(workspaceKey)}/${id}/rotate_secret`, { method: "POST" }, "Failed to rotate secret");
  }

  function testWebhook(workspaceKey: string, id: string) {
    return request<WebhookTestResult>(`${baseURL(workspaceKey)}/${id}/test`, { method: "POST" }, "Failed to send test event");
  }

  function listDeliveries(workspaceKey: string, id: string, page: number, perPage: number) {
    return request<WebhookDeliveryPage>(
      `${baseURL(workspaceKey)}/${id}/deliveries?page=${page}&per_page=${perPage}`,
      { method: "GET" },
      "Failed to load deliveries"
    );
  }

  function redeliver(workspaceKey: string, id: string, deliveryId: string) {
    return request<void>(
      `${baseURL(workspaceKey)}/${id}/deliveries/${deliveryId}/redeliver`,
      { method: "POST" },
      "Failed to redeliver"
    );
  }

  function fetchWebhookSettings() {
    return request<WebhookSettings>("/api/v1/admin/settings/webhooks", { method: "GET" }, "Failed to load webhook settings");
  }

  function updateWebhookSettings(settings: WebhookSettings) {
    return request<WebhookSettings>(
      "/api/v1/admin/settings/webhooks",
      { method: "PUT", body: JSON.stringify(settings) },
      "Failed to save webhook settings"
    );
  }

  return {
    listWebhooks,
    createWebhook,
    updateWebhook,
    deleteWebhook,
    rotateWebhookSecret,
    testWebhook,
    listDeliveries,
    redeliver,
    fetchWebhookSettings,
    updateWebhookSettings,
  };
}
