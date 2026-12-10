export interface AssistantSettings {
  enabled: boolean;
  provider: "openai" | "anthropic" | "openrouter" | "bedrock" | "openai_compatible";
  model: string;
  api_key: string;
  aws_region: string;
  base_url: string;
}

export interface BrandingSettings {
  enabled: boolean;
  app_name: string;
  logo_url: string | null;
  favicon_url: string | null;
}

export type BrandingAsset = "logo" | "favicon";

export interface SSOProviderConfig {
  slug: string;
  name: string;
  enabled: boolean;
  issuer_url: string;
  client_id: string;
  client_secret: string;
  redirect_uri: string;
  allowed_domains: string[];
  account_url: string;
}

export interface SSOSettings {
  providers: SSOProviderConfig[];
}

export interface NewUserDefaultProject {
  project_id: string;
  role: "guest" | "member";
  project_key?: string;
  project_name?: string;
  workspace_name?: string;
}

export interface NewUserDefaults {
  projects: NewUserDefaultProject[];
}

export interface SSOProviderPublic {
  slug: string;
  name: string;
  brand: "google" | "oidc";
  account_url?: string;
}

export interface SSOProvidersPublic {
  providers: SSOProviderPublic[];
}

export interface DashboardMessage {
  content: string;
}

export interface UpdateCheckSettings {
  enabled: boolean;
}

export interface SearchSettings {
  typo_threshold: number;
}

export interface PATSettings {
  max_lifetime_days: number | null;
  tokens_shortened?: number;
}

export interface SignupSettings {
  enabled: boolean;
}

export interface MattermostSettings {
  enabled: boolean;
  server_url: string;
  bot_token: string;
  assistant_enabled: boolean;
  app_url: string;
}

export interface SMTPSettings {
  enabled: boolean;
  host: string;
  port: number;
  username: string;
  password: string;
  from_address: string;
  from_name: string;
  tls_mode: "starttls" | "tls";
  app_url: string;
  embed_logo: boolean;
}

export interface FeedbackSettings {
  receive_enabled: boolean;
  send_to_main_enabled: boolean;
  store_sent_locally: boolean;
}

export interface FeedbackPublicSettings {
  send_to_main_enabled: boolean;
  store_sent_locally: boolean;
}

const branding = ref<BrandingSettings>({
  enabled: false,
  app_name: "Bureaucat",
  logo_url: null,
  favicon_url: null,
});

const brandingLoaded = ref(false);

const signupSettings = ref<SignupSettings>({ enabled: true });
const signupSettingsLoaded = ref(false);

const ssoProviders = ref<SSOProvidersPublic>({ providers: [] });
const ssoProvidersLoaded = ref(false);

const feedbackPublic = ref<FeedbackPublicSettings>({
  send_to_main_enabled: false,
  store_sent_locally: true,
});
const feedbackPublicLoaded = ref(false);

export function useSettings() {
  const { getAuthHeader } = useAuth();

  // Computed app name - returns custom name if enabled, otherwise "Bureaucat"
  const appName = computed(() => {
    if (branding.value.enabled && branding.value.app_name) {
      return branding.value.app_name;
    }
    return "Bureaucat";
  });

  const logoUrl = computed(() => (branding.value.enabled ? branding.value.logo_url : null));
  const faviconUrl = computed(() =>
    branding.value.enabled ? branding.value.favicon_url ?? branding.value.logo_url : null
  );

  async function fetchBranding(): Promise<void> {
    if (brandingLoaded.value) return;

    try {
      const response = await fetch("/api/v1/settings/branding");
      if (response.ok) {
        const data = await response.json();
        branding.value = data;
      }
    } catch {
      // Use defaults on error
    } finally {
      brandingLoaded.value = true;
    }
  }

  async function updateBranding(
    settings: Pick<BrandingSettings, "enabled" | "app_name">
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/branding", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        credentials: "include",
        body: JSON.stringify(settings),
      });

      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Failed to update branding" };
      }

      const data = await response.json();
      branding.value = data;
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- Signup Settings ---

  async function fetchSignupSettings(): Promise<void> {
    if (signupSettingsLoaded.value) return;

    try {
      const response = await fetch("/api/v1/settings/signup");
      if (response.ok) {
        const data = await response.json();
        signupSettings.value = data;
      }
    } catch {
      // Default: enabled
    } finally {
      signupSettingsLoaded.value = true;
    }
  }

  async function updateSignupSettings(
    settings: SignupSettings
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/signup", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        credentials: "include",
        body: JSON.stringify(settings),
      });

      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Failed to update signup settings" };
      }

      const data = await response.json();
      signupSettings.value = data;
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- Dashboard Message ---

  async function fetchDashboardMessage(): Promise<string> {
    try {
      const response = await fetch("/api/v1/settings/dashboard_message", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      if (!response.ok) return "";
      const data: DashboardMessage = await response.json();
      return data.content;
    } catch {
      return "";
    }
  }

  async function updateDashboardMessage(
    content: string
  ): Promise<{ success: boolean; data?: DashboardMessage; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/dashboard_message", {
        method: "PUT",
        headers: { "Content-Type": "application/json", ...getAuthHeader() },
        credentials: "include",
        body: JSON.stringify({ content }),
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to update dashboard message" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- New User Defaults ---

  async function fetchNewUserDefaults(): Promise<{ success: boolean; data?: NewUserDefaults; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/new_user_defaults", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to fetch new user defaults" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateNewUserDefaults(
    settings: NewUserDefaults
  ): Promise<{ success: boolean; data?: NewUserDefaults; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/new_user_defaults", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        credentials: "include",
        body: JSON.stringify(settings),
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to update new user defaults" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- Search Settings ---

  async function fetchSearchSettings(): Promise<{ success: boolean; data?: SearchSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/search", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to fetch search settings" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateSearchSettings(
    settings: SearchSettings
  ): Promise<{ success: boolean; data?: SearchSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/search", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        credentials: "include",
        body: JSON.stringify(settings),
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to update search settings" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- Personal Access Token Settings ---

  async function fetchPATSettings(): Promise<{ success: boolean; data?: PATSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/pat", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to fetch token settings" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updatePATSettings(settings: PATSettings): Promise<{ success: boolean; data?: PATSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/pat", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        credentials: "include",
        body: JSON.stringify(settings),
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to update token settings" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- Update Check Settings ---

  async function fetchUpdateCheckSettings(): Promise<{ success: boolean; data?: UpdateCheckSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/update_check", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to fetch update settings" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateUpdateCheckSettings(
    settings: UpdateCheckSettings
  ): Promise<{ success: boolean; data?: UpdateCheckSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/update_check", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        credentials: "include",
        body: JSON.stringify(settings),
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to update update settings" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- SSO Settings ---

  async function fetchSSOProviders(): Promise<void> {
    if (ssoProvidersLoaded.value) return;

    try {
      const response = await fetch("/api/v1/settings/sso");
      if (response.ok) {
        const data: SSOProvidersPublic = await response.json();
        ssoProviders.value = { providers: data.providers ?? [] };
      }
    } catch {
      // Use defaults on error
    } finally {
      ssoProvidersLoaded.value = true;
    }
  }

  async function fetchSSOSettings(): Promise<{ success: boolean; data?: SSOSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/sso", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });

      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Failed to fetch SSO settings" };
      }

      const data = await response.json();
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateSSOSettings(
    settings: SSOSettings
  ): Promise<{ success: boolean; data?: SSOSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/sso", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        credentials: "include",
        body: JSON.stringify(settings),
      });

      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Failed to update SSO settings" };
      }

      const data = await response.json();
      ssoProvidersLoaded.value = false;
      fetchSSOProviders();
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- Mattermost Settings ---

  async function fetchMattermostSettings(): Promise<{ success: boolean; data?: MattermostSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/mattermost", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });

      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Failed to fetch Mattermost settings" };
      }

      const data = await response.json();
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateMattermostSettings(
    settings: MattermostSettings
  ): Promise<{ success: boolean; data?: MattermostSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/mattermost", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        credentials: "include",
        body: JSON.stringify(settings),
      });

      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Failed to update Mattermost settings" };
      }

      const data = await response.json();
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- Feedback Settings ---

  async function fetchFeedbackPublicSettings(): Promise<void> {
    if (feedbackPublicLoaded.value) return;
    try {
      const response = await fetch("/api/v1/settings/feedback");
      if (response.ok) {
        feedbackPublic.value = await response.json();
      }
    } catch {
      // Stay with defaults.
    } finally {
      feedbackPublicLoaded.value = true;
    }
  }

  async function fetchFeedbackSettings(): Promise<{ success: boolean; data?: FeedbackSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/feedback", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Failed to fetch feedback settings" };
      }
      return { success: true, data: await response.json() };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateFeedbackSettings(
    settings: FeedbackSettings
  ): Promise<{ success: boolean; data?: FeedbackSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/feedback", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        credentials: "include",
        body: JSON.stringify(settings),
      });
      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Failed to update feedback settings" };
      }
      const data = await response.json();
      // Keep the public-facing cache in sync so the sidebar updates without reload.
      feedbackPublic.value = {
        send_to_main_enabled: data.send_to_main_enabled,
        store_sent_locally: data.store_sent_locally,
      };
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function testMattermostConnection(): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/mattermost/test", {
        method: "POST",
        headers: { ...getAuthHeader() },
        credentials: "include",
      });

      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Connection test failed" };
      }

      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- SMTP Settings ---

  async function fetchSMTPSettings(): Promise<{ success: boolean; data?: SMTPSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/smtp", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Failed to fetch SMTP settings" };
      }
      return { success: true, data: await response.json() };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateSMTPSettings(
    settings: SMTPSettings
  ): Promise<{ success: boolean; data?: SMTPSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/smtp", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          ...getAuthHeader(),
        },
        credentials: "include",
        body: JSON.stringify(settings),
      });
      if (!response.ok) {
        const data = await response.json();
        return { success: false, error: data.message || "Failed to update SMTP settings" };
      }
      return { success: true, data: await response.json() };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function testSMTPSettings(to: string, template = "connection"): Promise<{ success: boolean; message?: string; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/smtp/test", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...getAuthHeader() },
        credentials: "include",
        body: JSON.stringify({ to, template }),
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to send test email" };
      }
      return { success: true, message: data.message };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  // --- Assistant Settings ---

  async function fetchAssistantSettings(): Promise<{ success: boolean; data?: AssistantSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/assistant", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to fetch assistant settings" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function updateAssistantSettings(
    settings: AssistantSettings
  ): Promise<{ success: boolean; data?: AssistantSettings; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/assistant", {
        method: "PUT",
        headers: { "Content-Type": "application/json", ...getAuthHeader() },
        credentials: "include",
        body: JSON.stringify(settings),
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Failed to update assistant settings" };
      }
      return { success: true, data };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function testAssistantSettings(): Promise<{ success: boolean; message?: string; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/assistant/test", {
        method: "POST",
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || "Assistant test failed" };
      }
      return { success: true, message: data.message };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  async function uploadBrandingAsset(
    asset: BrandingAsset,
    file: File
  ): Promise<{ success: boolean; error?: string }> {
    const body = new FormData();
    body.append("file", file);
    return sendBrandingAsset(asset, { method: "PUT", body });
  }

  async function removeBrandingAsset(asset: BrandingAsset): Promise<{ success: boolean; error?: string }> {
    return sendBrandingAsset(asset, { method: "DELETE" });
  }

  async function sendBrandingAsset(
    asset: BrandingAsset,
    init: RequestInit
  ): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch(`/api/v1/admin/settings/branding/${asset}`, {
        ...init,
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      const data = await response.json();
      if (!response.ok) {
        return { success: false, error: data.message || `Failed to update ${asset}` };
      }
      branding.value = data;
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  return {
    branding,
    appName,
    logoUrl,
    faviconUrl,
    brandingLoaded,
    fetchBranding,
    updateBranding,
    uploadBrandingAsset,
    removeBrandingAsset,
    signupSettings,
    signupSettingsLoaded,
    fetchSignupSettings,
    updateSignupSettings,
    fetchDashboardMessage,
    updateDashboardMessage,
    ssoProviders,
    ssoProvidersLoaded,
    fetchSSOProviders,
    fetchSSOSettings,
    updateSSOSettings,
    fetchNewUserDefaults,
    updateNewUserDefaults,
    fetchSearchSettings,
    updateSearchSettings,
    fetchPATSettings,
    updatePATSettings,
    fetchUpdateCheckSettings,
    updateUpdateCheckSettings,
    fetchMattermostSettings,
    updateMattermostSettings,
    testMattermostConnection,
    fetchSMTPSettings,
    updateSMTPSettings,
    testSMTPSettings,
    fetchAssistantSettings,
    updateAssistantSettings,
    testAssistantSettings,
    feedbackPublic,
    feedbackPublicLoaded,
    fetchFeedbackPublicSettings,
    fetchFeedbackSettings,
    updateFeedbackSettings,
  };
}
