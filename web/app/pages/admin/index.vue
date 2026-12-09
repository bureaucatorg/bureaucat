<script setup lang="ts">
import { Users, Key, Shield, ArrowRight, Loader2, Upload, CheckCircle2, Copy, Check, MessageSquare, MessageCircle, Mail, UserPlus, BarChart3, Trash2, Network, Bot } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { SSOSettings, MattermostSettings, SMTPSettings, AssistantSettings, BrandingAsset } from "~/composables/useSettings";
import { ACTIVITY_TYPE_LABELS } from "~/types";

definePageMeta({
  middleware: ["admin"],
});

useSeoMeta({ title: "Admin" });

const { branding, updateBranding, uploadBrandingAsset, removeBrandingAsset, signupSettings, updateSignupSettings, fetchSignupSettings, fetchDashboardMessage, updateDashboardMessage, fetchSSOSettings, updateSSOSettings, fetchMattermostSettings, updateMattermostSettings, testMattermostConnection, fetchSMTPSettings, updateSMTPSettings, testSMTPSettings, fetchAssistantSettings, updateAssistantSettings, testAssistantSettings } = useSettings();
const { getAuthHeader, user } = useAuth();

const brandingForm = ref({
  enabled: branding.value.enabled,
  app_name: branding.value.app_name,
});

const savingBranding = ref(false);

const brandingAssets = [
  { asset: "logo", label: "Logo", accept: "image/png", hint: "PNG up to 256 KB. Used in the navbar, error page and emails." },
  { asset: "favicon", label: "Favicon", accept: "image/png,image/x-icon,.ico", hint: "PNG or ICO up to 64 KB. Falls back to the logo." },
] as const;
const brandingFileInput = ref<HTMLInputElement | null>(null);
const pendingAsset = ref<BrandingAsset>("logo");
const assetBusy = ref<BrandingAsset | null>(null);

function assetUrl(asset: BrandingAsset) {
  return asset === "logo" ? branding.value.logo_url : branding.value.favicon_url;
}

function pickBrandingFile(asset: BrandingAsset, accept: string) {
  const input = brandingFileInput.value;
  if (!input) return;
  pendingAsset.value = asset;
  input.accept = accept;
  input.value = "";
  input.click();
}

async function runAssetAction(asset: BrandingAsset, action: () => Promise<{ success: boolean; error?: string }>) {
  assetBusy.value = asset;
  const result = await action();
  assetBusy.value = null;
  if (result.success) {
    toast.success(asset === "logo" ? "Logo updated" : "Favicon updated");
  } else {
    toast.error(result.error || "Failed to update image");
  }
}

function handleBrandingFile(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0];
  const asset = pendingAsset.value;
  if (file) runAssetAction(asset, () => uploadBrandingAsset(asset, file));
}

// Sync form with branding when it changes
watch(() => [branding.value.enabled, branding.value.app_name] as const, ([enabled, appName]) => {
  brandingForm.value.enabled = enabled;
  brandingForm.value.app_name = appName;
}, { immediate: true });

async function handleSaveBranding() {
  savingBranding.value = true;
  const result = await updateBranding({
    enabled: brandingForm.value.enabled,
    app_name: brandingForm.value.app_name || "Bureaucat",
  });
  savingBranding.value = false;

  if (result.success) {
    toast.success("Branding settings saved");
  } else {
    toast.error(result.error || "Failed to save branding settings");
  }
}

const { uploadFiles } = useFileAttach();
const dashboardMessage = ref("");
const dashboardMessageLoaded = ref(false);
const savingDashboardMessage = ref(false);

async function loadDashboardMessage() {
  dashboardMessage.value = await fetchDashboardMessage();
  dashboardMessageLoaded.value = true;
}

async function handleSaveDashboardMessage() {
  savingDashboardMessage.value = true;
  const result = await updateDashboardMessage(dashboardMessage.value);
  savingDashboardMessage.value = false;
  if (result.success) {
    toast.success("Dashboard message saved");
  } else {
    toast.error(result.error || "Failed to save dashboard message");
  }
}

// Signup settings
const savingSignup = ref(false);

async function handleToggleSignup(enabled: boolean) {
  savingSignup.value = true;
  const result = await updateSignupSettings({ enabled });
  savingSignup.value = false;

  if (result.success) {
    toast.success(enabled ? "Signups enabled" : "Signups disabled");
  } else {
    toast.error(result.error || "Failed to update signup settings");
  }
}

// Plane import state
interface ImportSummary {
  users_created: number;
  users_skipped: number;
  projects_created: number;
  states_created: number;
  labels_created: number;
  tasks_created: number;
  assignees_linked: number;
  labels_assigned: number;
  comments_created: number;
}

const selectedFile = ref<File | null>(null);
const importing = ref(false);
const importResult = ref<ImportSummary | null>(null);
const fileInputRef = ref<HTMLInputElement | null>(null);

function handleFileSelect(event: Event) {
  const target = event.target as HTMLInputElement;
  selectedFile.value = target.files?.[0] ?? null;
  importResult.value = null;
}

async function handlePlaneImport() {
  if (!selectedFile.value) return;
  importing.value = true;
  importResult.value = null;

  const formData = new FormData();
  formData.append("file", selectedFile.value);

  try {
    const response = await fetch("/api/v1/admin/import/plane", {
      method: "POST",
      headers: {
        ...getAuthHeader(),
      },
      credentials: "include",
      body: formData,
    });

    const data = await response.json();

    if (!response.ok) {
      toast.error(data.message || "Import failed");
      return;
    }

    importResult.value = data.summary;
    toast.success(data.message || "Import completed");
  } catch {
    toast.error("Network error during import");
  } finally {
    importing.value = false;
  }
}

// SSO Settings
const ssoForm = ref<SSOSettings>({
  google: { enabled: false, client_id: "", client_secret: "", redirect_uri: "", allowed_domains: [] },
  zitadel: { enabled: false, client_id: "", client_secret: "", issuer_url: "", redirect_uri: "", allowed_domains: [] },
});
const ssoAllowedDomains = ref({ google: "", zitadel: "" });

function parseDomains(input: string): string[] {
  return input.split(/[\s,]+/).filter(Boolean);
}

const savingSSO = ref(false);
const ssoLoaded = ref(false);
const copiedField = ref("");

function getRedirectURI(provider: string): string {
  if (import.meta.client) {
    return `${window.location.origin}/api/v1/auth/sso/${provider}/callback`;
  }
  return `/api/v1/auth/sso/${provider}/callback`;
}

function applySSOSettings(data: SSOSettings) {
  ssoForm.value = {
    google: {
      enabled: data.google?.enabled || false,
      client_id: data.google?.client_id || "",
      client_secret: data.google?.client_secret || "",
      redirect_uri: data.google?.redirect_uri || "",
      allowed_domains: data.google?.allowed_domains || [],
    },
    zitadel: {
      enabled: data.zitadel?.enabled || false,
      client_id: data.zitadel?.client_id || "",
      client_secret: data.zitadel?.client_secret || "",
      issuer_url: data.zitadel?.issuer_url || "",
      redirect_uri: data.zitadel?.redirect_uri || "",
      allowed_domains: data.zitadel?.allowed_domains || [],
    },
  };
  ssoAllowedDomains.value = {
    google: ssoForm.value.google.allowed_domains.join(", "),
    zitadel: ssoForm.value.zitadel.allowed_domains.join(", "),
  };
}

async function loadSSOSettings() {
  const result = await fetchSSOSettings();
  if (result.success && result.data) applySSOSettings(result.data);
  ssoLoaded.value = true;
}

async function handleSaveSSO() {
  savingSSO.value = true;
  ssoForm.value.google.allowed_domains = parseDomains(ssoAllowedDomains.value.google);
  ssoForm.value.zitadel.allowed_domains = parseDomains(ssoAllowedDomains.value.zitadel);
  const result = await updateSSOSettings(ssoForm.value);
  savingSSO.value = false;

  if (result.success) {
    if (result.data) applySSOSettings(result.data);
    toast.success("SSO settings saved");
  } else {
    toast.error(result.error || "Failed to save SSO settings");
  }
}

async function copyToClipboard(text: string, field: string) {
  try {
    await navigator.clipboard.writeText(text);
    copiedField.value = field;
    setTimeout(() => { copiedField.value = ""; }, 2000);
  } catch {
    toast.error("Failed to copy");
  }
}

// Mattermost Settings
const mattermostForm = ref<MattermostSettings>({
  enabled: false,
  server_url: "",
  bot_token: "",
  assistant_enabled: false,
  app_url: "",
});
const savingMattermost = ref(false);
const testingMattermost = ref(false);
const mattermostLoaded = ref(false);

async function loadMattermostSettings() {
  const result = await fetchMattermostSettings();
  if (result.success && result.data) {
    mattermostForm.value = { ...mattermostForm.value, ...result.data };
  }
  if (!mattermostForm.value.app_url) {
    mattermostForm.value.app_url = window.location.origin;
  }
  mattermostLoaded.value = true;
}

async function handleSaveMattermost() {
  savingMattermost.value = true;
  const result = await updateMattermostSettings(mattermostForm.value);
  savingMattermost.value = false;

  if (result.success) {
    if (result.data) {
      mattermostForm.value = { ...mattermostForm.value, ...result.data };
    }
    toast.success("Mattermost settings saved");
  } else {
    toast.error(result.error || "Failed to save Mattermost settings");
  }
}

async function handleTestMattermost() {
  testingMattermost.value = true;
  const result = await testMattermostConnection();
  testingMattermost.value = false;

  if (result.success) {
    toast.success("Mattermost connection successful");
  } else {
    toast.error(result.error || "Connection test failed");
  }
}

// SMTP Settings
const smtpForm = ref<SMTPSettings>({
  enabled: false,
  host: "",
  port: 587,
  username: "",
  password: "",
  from_address: "",
  from_name: "",
  tls_mode: "starttls",
  app_url: "",
  embed_logo: true,
});
const savingSMTP = ref(false);
const testingSMTP = ref(false);
const smtpLoaded = ref(false);

async function loadSMTPSettings() {
  const result = await fetchSMTPSettings();
  if (result.success && result.data) {
    smtpForm.value = { ...smtpForm.value, ...result.data };
  }
  if (!smtpForm.value.app_url) {
    smtpForm.value.app_url = window.location.origin;
  }
  smtpLoaded.value = true;
}

async function handleSaveSMTP() {
  savingSMTP.value = true;
  const result = await updateSMTPSettings({ ...smtpForm.value, port: Number(smtpForm.value.port) });
  savingSMTP.value = false;

  if (result.success) {
    if (result.data) {
      smtpForm.value = { ...smtpForm.value, ...result.data };
    }
    toast.success("Email settings saved");
  } else {
    toast.error(result.error || "Failed to save email settings");
  }
}

const showTestEmailDialog = ref(false);
const testEmailTo = ref("");
const testEmailTemplate = ref("connection");
const testEmailTemplates = [
  { value: "connection", label: "Connection test" },
  ...Object.entries(ACTIVITY_TYPE_LABELS)
    .filter(([value]) => value !== "task_deleted")
    .map(([value, label]) => ({
      value,
      label: `Notification: ${label}`,
    })),
  { value: "description_updated", label: "Notification: updated the description" },
  { value: "batched", label: "Notification: several updates batched" },
  { value: "workflow", label: "Notification: workflow assignee changes" },
  { value: "everything", label: "Notification: every activity type (long digest)" },
];

function openTestEmailDialog() {
  testEmailTo.value = user.value?.email || "";
  showTestEmailDialog.value = true;
}

async function handleTestSMTP() {
  testingSMTP.value = true;
  const result = await testSMTPSettings(testEmailTo.value.trim(), testEmailTemplate.value);
  testingSMTP.value = false;

  if (result.success) {
    showTestEmailDialog.value = false;
    toast.success(result.message || "Test email sent");
  } else {
    toast.error(result.error || "Failed to send test email");
  }
}

// Assistant Settings
const assistantForm = ref<AssistantSettings>({
  enabled: false,
  provider: "anthropic",
  model: "",
  api_key: "",
  aws_region: "",
  base_url: "",
});
const savingAssistant = ref(false);
const testingAssistant = ref(false);
const assistantModelPlaceholders: Record<AssistantSettings["provider"], string> = {
  openai: "gpt-5",
  anthropic: "claude-opus-5-5",
  openrouter: "vendor/model, e.g. openai/gpt-5",
  bedrock: "Bedrock model or inference profile ID",
  openai_compatible: "e.g. qwen3:32b",
};

async function loadAssistantSettings() {
  const result = await fetchAssistantSettings();
  if (result.success && result.data) {
    assistantForm.value = { ...assistantForm.value, ...result.data };
  }
}

async function handleSaveAssistant() {
  savingAssistant.value = true;
  const result = await updateAssistantSettings(assistantForm.value);
  savingAssistant.value = false;

  if (result.success) {
    if (result.data) {
      assistantForm.value = { ...assistantForm.value, ...result.data };
    }
    toast.success("Assistant settings saved");
  } else {
    toast.error(result.error || "Failed to save assistant settings");
  }
}

async function handleTestAssistant() {
  testingAssistant.value = true;
  const result = await testAssistantSettings();
  testingAssistant.value = false;

  if (result.success) {
    toast.success(result.message || "Assistant is working");
  } else {
    toast.error(result.error || "Assistant test failed");
  }
}

onMounted(() => {
  fetchSignupSettings();
  loadDashboardMessage();
  loadSSOSettings();
  loadMattermostSettings();
  loadSMTPSettings();
  loadAssistantSettings();
});

const adminModels = [
  {
    title: "Users",
    description: "Manage user accounts, create new users, and control access levels",
    icon: Users,
    href: "/admin/model/users",
    color: "text-blue-500",
    bgColor: "bg-blue-500/10",
  },
  {
    title: "Tokens",
    description: "Monitor active sessions, revoke tokens, and cleanup expired sessions",
    icon: Key,
    href: "/admin/model/tokens",
    color: "text-amber-500",
    bgColor: "bg-amber-500/10",
  },
  {
    title: "Stats",
    description: "View system-wide metrics and activity trends across workspaces",
    icon: BarChart3,
    href: "/admin/stats",
    color: "text-green-500",
    bgColor: "bg-green-500/10",
  },
  {
    title: "Graph View",
    description: "Visualize tasks and the users assigned to them",
    icon: Network,
    href: "/admin/graph",
    color: "text-purple-500",
    bgColor: "bg-purple-500/10",
  },
  {
    title: "Deleted Projects",
    description: "Review soft-deleted projects and restore them if needed",
    icon: Trash2,
    href: "/admin/model/deleted-projects",
    color: "text-red-500",
    bgColor: "bg-red-500/10",
  },
];
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <Navbar />

    <main id="main-content" class="flex-1">
      <div class="mx-auto max-w-6xl px-6 py-12">
        <div class="mb-8">
          <div class="flex items-center gap-3 mb-2">
            <div class="flex size-10 items-center justify-center rounded-lg bg-foreground">
              <Shield class="size-5 text-background" />
            </div>
            <h1 class="text-3xl font-bold tracking-tight">Admin Dashboard</h1>
          </div>
          <p class="text-muted-foreground">
            Manage your application's data and settings
          </p>
        </div>

        <div class="grid gap-4 sm:grid-cols-2">
          <NuxtLink
            v-for="model in adminModels"
            :key="model.title"
            :to="model.href"
            class="group"
          >
            <Card class="h-full transition-all hover:border-foreground/20 hover:shadow-lg">
              <CardHeader>
                <div class="flex items-center justify-between">
                  <div :class="[model.bgColor, 'flex size-12 items-center justify-center rounded-lg']">
                    <component :is="model.icon" :class="['size-6', model.color]" />
                  </div>
                  <ArrowRight class="size-5 text-muted-foreground transition-transform group-hover:translate-x-1" />
                </div>
                <CardTitle class="mt-4">{{ model.title }}</CardTitle>
                <CardDescription>{{ model.description }}</CardDescription>
              </CardHeader>
            </Card>
          </NuxtLink>
        </div>

        <!-- Data Import -->
        <div class="mt-12">
          <div class="mb-4">
            <h2 class="text-xl font-semibold">Data Import</h2>
            <p class="text-sm text-muted-foreground">
              Import data from external project management tools
            </p>
          </div>

          <Card>
            <CardHeader>
              <div class="flex items-center gap-3">
                <div class="flex size-10 items-center justify-center rounded-lg bg-emerald-500/10">
                  <Upload class="size-5 text-emerald-500" />
                </div>
                <div>
                  <CardTitle>Import from Plane.so</CardTitle>
                  <CardDescription>
                    Upload a PostgreSQL dump file to import projects, tasks, users, and comments
                  </CardDescription>
                </div>
              </div>
            </CardHeader>
            <CardContent>
              <div class="space-y-4">
                <div class="flex items-center gap-4">
                  <input
                    ref="fileInputRef"
                    type="file"
                    accept=".sql"
                    class="block w-full text-sm text-muted-foreground file:mr-4 file:rounded-md file:border-0 file:bg-primary file:px-4 file:py-2 file:text-sm file:font-medium file:text-primary-foreground hover:file:bg-primary/90 file:cursor-pointer"
                    @change="handleFileSelect"
                  />
                </div>

                <div v-if="selectedFile" class="text-sm text-muted-foreground">
                  Selected: {{ selectedFile.name }} ({{ (selectedFile.size / 1024 / 1024).toFixed(1) }} MB)
                </div>

                <Button
                  @click="handlePlaneImport"
                  :disabled="!selectedFile || importing"
                >
                  <Loader2 v-if="importing" class="mr-2 size-4 animate-spin" />
                  <Upload v-else class="mr-2 size-4" />
                  {{ importing ? 'Importing...' : 'Start Import' }}
                </Button>

                <!-- Import Results -->
                <div v-if="importResult" class="mt-4 rounded-lg border bg-muted/50 p-4">
                  <div class="flex items-center gap-2 mb-3">
                    <CheckCircle2 class="size-5 text-emerald-500" />
                    <p class="font-medium">Import Complete</p>
                  </div>
                  <div class="grid grid-cols-2 gap-3 sm:grid-cols-3">
                    <div class="text-sm">
                      <span class="text-muted-foreground">Users created:</span>
                      <span class="ml-1 font-medium">{{ importResult.users_created }}</span>
                    </div>
                    <div class="text-sm">
                      <span class="text-muted-foreground">Users skipped:</span>
                      <span class="ml-1 font-medium">{{ importResult.users_skipped }}</span>
                    </div>
                    <div class="text-sm">
                      <span class="text-muted-foreground">Projects:</span>
                      <span class="ml-1 font-medium">{{ importResult.projects_created }}</span>
                    </div>
                    <div class="text-sm">
                      <span class="text-muted-foreground">States:</span>
                      <span class="ml-1 font-medium">{{ importResult.states_created }}</span>
                    </div>
                    <div class="text-sm">
                      <span class="text-muted-foreground">Labels:</span>
                      <span class="ml-1 font-medium">{{ importResult.labels_created }}</span>
                    </div>
                    <div class="text-sm">
                      <span class="text-muted-foreground">Tasks:</span>
                      <span class="ml-1 font-medium">{{ importResult.tasks_created }}</span>
                    </div>
                    <div class="text-sm">
                      <span class="text-muted-foreground">Assignees:</span>
                      <span class="ml-1 font-medium">{{ importResult.assignees_linked }}</span>
                    </div>
                    <div class="text-sm">
                      <span class="text-muted-foreground">Labels linked:</span>
                      <span class="ml-1 font-medium">{{ importResult.labels_assigned }}</span>
                    </div>
                    <div class="text-sm">
                      <span class="text-muted-foreground">Comments:</span>
                      <span class="ml-1 font-medium">{{ importResult.comments_created }}</span>
                    </div>
                  </div>
                </div>
              </div>
            </CardContent>
          </Card>
        </div>

        <!-- Branding Settings -->
        <div class="mt-12">
          <div class="mb-4">
            <h2 class="text-xl font-semibold">Branding</h2>
            <p class="text-sm text-muted-foreground">
              Customize the application name and appearance
            </p>
          </div>

          <Card>
            <CardContent class="pt-6">
              <div class="space-y-6">
                <!-- Toggle -->
                <div class="flex items-center justify-between">
                  <div>
                    <p class="font-medium">Hide from the bureaucrats 😾</p>
                    <p class="text-sm text-muted-foreground">
                      Replace "Bureaucat" with a custom name and logo
                    </p>
                  </div>
                  <Switch
                    :checked="brandingForm.enabled"
                    @update:checked="brandingForm.enabled = $event"
                  />
                </div>

                <!-- Custom name input - always visible when toggle is on -->
                <div v-if="brandingForm.enabled" class="space-y-2">
                  <Label for="app-name">Custom Application Name</Label>
                  <Input
                    id="app-name"
                    v-model="brandingForm.app_name"
                    placeholder="Enter a custom name"
                    :disabled="savingBranding"
                  />
                </div>

                <div v-if="brandingForm.enabled" class="space-y-3">
                  <div class="grid gap-4 sm:grid-cols-2">
                    <div v-for="item in brandingAssets" :key="item.asset" class="space-y-2">
                      <Label>{{ item.label }}</Label>
                      <div class="flex items-center gap-3 rounded-md border p-3">
                        <div class="flex h-10 w-16 shrink-0 items-center justify-center rounded bg-muted">
                          <img v-if="assetUrl(item.asset)" :src="assetUrl(item.asset)!" alt="" class="max-h-8 max-w-14 object-contain" >
                          <span v-else class="text-xs text-muted-foreground">Default</span>
                        </div>
                        <div class="flex flex-wrap gap-2">
                          <Button size="sm" variant="outline" :disabled="assetBusy !== null" @click="pickBrandingFile(item.asset, item.accept)">
                            <Loader2 v-if="assetBusy === item.asset" class="mr-2 size-4 animate-spin" />
                            <Upload v-else class="mr-2 size-4" />
                            Upload
                          </Button>
                          <Button
                            v-if="assetUrl(item.asset)"
                            size="sm"
                            variant="ghost"
                            :disabled="assetBusy !== null"
                            @click="runAssetAction(item.asset, () => removeBrandingAsset(item.asset))"
                          >
                            <Trash2 class="mr-2 size-4" />
                            Remove
                          </Button>
                        </div>
                      </div>
                      <p class="text-xs text-muted-foreground">{{ item.hint }}</p>
                    </div>
                  </div>
                  <p class="text-xs text-muted-foreground">
                    Images save immediately and are shown while custom branding is enabled.
                  </p>
                  <input ref="brandingFileInput" type="file" class="hidden" @change="handleBrandingFile" >
                </div>

                <!-- Save button -->
                <div class="flex justify-end pt-2">
                  <Button @click="handleSaveBranding">
                    <Loader2 v-if="savingBranding" class="mr-2 size-4 animate-spin" />
                    Save Changes
                  </Button>
                </div>
              </div>
            </CardContent>
          </Card>
        </div>

        <!-- Dashboard Message -->
        <div class="mt-12">
          <div class="mb-4">
            <h2 class="text-xl font-semibold">Dashboard Message</h2>
            <p class="text-sm text-muted-foreground">
              Shown to everyone below the dashboard greeting. Attach files to link them. Leave empty to hide.
            </p>
          </div>

          <Card>
            <CardContent class="space-y-4 pt-6">
              <TiptapEditor
                v-if="dashboardMessageLoaded"
                v-model="dashboardMessage"
                compact
                :disabled="savingDashboardMessage"
                :upload-handler="uploadFiles"
              />
              <div class="flex justify-end">
                <Button :disabled="savingDashboardMessage || !dashboardMessageLoaded" @click="handleSaveDashboardMessage">
                  <Loader2 v-if="savingDashboardMessage" class="mr-2 size-4 animate-spin" />
                  Save Changes
                </Button>
              </div>
            </CardContent>
          </Card>
        </div>

        <!-- Search -->
        <div class="mt-12">
          <div class="mb-4">
            <h2 class="text-xl font-semibold">Search</h2>
            <p class="text-sm text-muted-foreground">
              Tune typo-tolerant matching for search across tasks, comments, attachments and pages
            </p>
          </div>

          <SearchSettingsCard />
        </div>

        <!-- Personal Access Tokens -->
        <div class="mt-12">
          <div class="mb-4">
            <h2 class="text-xl font-semibold">Personal Access Tokens</h2>
            <p class="text-sm text-muted-foreground">
              Lifetime policy for tokens used by the API, CLI and MCP
            </p>
          </div>

          <PATSettingsCard />
        </div>

        <!-- Updates -->
        <div class="mt-12">
          <div class="mb-4">
            <h2 class="text-xl font-semibold">Updates</h2>
            <p class="text-sm text-muted-foreground">
              New version checks and release notes
            </p>
          </div>

          <UpdateCheckSettingsCard />
        </div>

        <!-- Authentication / SSO Settings -->
        <div class="mt-12">
          <div class="mb-4">
            <h2 class="text-xl font-semibold">Authentication</h2>
            <p class="text-sm text-muted-foreground">
              Configure signup and single sign-on (SSO) providers
            </p>
          </div>

          <div class="space-y-4">
            <!-- Public Signups -->
            <Card>
              <CardContent class="pt-6">
                <div class="flex items-center justify-between">
                  <div class="flex items-center gap-3">
                    <UserPlus class="size-5 text-muted-foreground" />
                    <div>
                      <p class="font-medium">Public Signups</p>
                      <p class="text-sm text-muted-foreground">
                        Allow new users to create accounts via the signup page
                      </p>
                    </div>
                  </div>
                  <Switch
                    :checked="signupSettings.enabled"
                    :disabled="savingSignup"
                    @update:checked="handleToggleSignup"
                  />
                </div>
              </CardContent>
            </Card>

            <NewUserDefaultsCard />

            <!-- Google SSO -->
            <Card>
              <CardContent class="pt-6">
                <div class="space-y-6">
                  <div class="flex items-center justify-between">
                    <div>
                      <p class="font-medium">Google SSO</p>
                      <p class="text-sm text-muted-foreground">
                        Allow users to sign in with their Google account
                      </p>
                    </div>
                    <Switch
                      :checked="ssoForm.google.enabled"
                      @update:checked="ssoForm.google.enabled = $event"
                    />
                  </div>

                  <div v-if="ssoForm.google.enabled" class="space-y-4">
                    <div class="space-y-2">
                      <Label for="google-client-id">Client ID</Label>
                      <Input
                        id="google-client-id"
                        v-model="ssoForm.google.client_id"
                        placeholder="xxxx.apps.googleusercontent.com"
                        :disabled="savingSSO"
                      />
                    </div>
                    <div class="space-y-2">
                      <Label for="google-client-secret">Client Secret</Label>
                      <Input
                        id="google-client-secret"
                        v-model="ssoForm.google.client_secret"
                        type="password"
                        placeholder="Enter client secret"
                        :disabled="savingSSO"
                      />
                    </div>
                    <div class="space-y-2">
                      <Label for="google-allowed-domains">Allowed email domains</Label>
                      <Input
                        id="google-allowed-domains"
                        v-model="ssoAllowedDomains.google"
                        placeholder="example.com, example.org"
                        :disabled="savingSSO"
                      />
                      <p class="text-xs text-muted-foreground">
                        Only these domains can sign in with Google, including existing users. Leave empty to allow all.
                      </p>
                    </div>
                    <div class="space-y-2">
                      <Label>Redirect URI</Label>
                      <div class="flex items-center gap-2">
                        <Input
                          :model-value="getRedirectURI('google')"
                          readonly
                          class="bg-muted font-mono text-xs"
                        />
                        <Button
                          variant="outline"
                          size="icon"
                          aria-label="Copy redirect URI"
                          @click="copyToClipboard(getRedirectURI('google'), 'google-redirect')"
                        >
                          <Check v-if="copiedField === 'google-redirect'" class="size-4 text-emerald-500" />
                          <Copy v-else class="size-4" />
                        </Button>
                      </div>
                      <p class="text-xs text-muted-foreground">
                        Add this URI to your Google Cloud Console OAuth credentials
                      </p>
                    </div>
                  </div>
                </div>
              </CardContent>
            </Card>

            <!-- Zitadel SSO -->
            <Card>
              <CardContent class="pt-6">
                <div class="space-y-6">
                  <div class="flex items-center justify-between">
                    <div>
                      <p class="font-medium">Zitadel SSO (OIDC)</p>
                      <p class="text-sm text-muted-foreground">
                        Allow users to sign in with Zitadel identity provider
                      </p>
                    </div>
                    <Switch
                      :checked="ssoForm.zitadel.enabled"
                      @update:checked="ssoForm.zitadel.enabled = $event"
                    />
                  </div>

                  <div v-if="ssoForm.zitadel.enabled" class="space-y-4">
                    <div class="space-y-2">
                      <Label for="zitadel-issuer">Issuer URL</Label>
                      <Input
                        id="zitadel-issuer"
                        v-model="ssoForm.zitadel.issuer_url"
                        placeholder="https://your-instance.zitadel.cloud"
                        :disabled="savingSSO"
                      />
                    </div>
                    <div class="space-y-2">
                      <Label for="zitadel-client-id">Client ID</Label>
                      <Input
                        id="zitadel-client-id"
                        v-model="ssoForm.zitadel.client_id"
                        placeholder="Enter client ID"
                        :disabled="savingSSO"
                      />
                    </div>
                    <div class="space-y-2">
                      <Label for="zitadel-client-secret">Client Secret</Label>
                      <Input
                        id="zitadel-client-secret"
                        v-model="ssoForm.zitadel.client_secret"
                        type="password"
                        placeholder="Enter client secret"
                        :disabled="savingSSO"
                      />
                    </div>
                    <div class="space-y-2">
                      <Label for="zitadel-allowed-domains">Allowed email domains</Label>
                      <Input
                        id="zitadel-allowed-domains"
                        v-model="ssoAllowedDomains.zitadel"
                        placeholder="example.com, example.org"
                        :disabled="savingSSO"
                      />
                      <p class="text-xs text-muted-foreground">
                        Only these domains can sign in with Zitadel, including existing users. Leave empty to allow all.
                      </p>
                    </div>
                    <div class="space-y-2">
                      <Label>Redirect URI</Label>
                      <div class="flex items-center gap-2">
                        <Input
                          :model-value="getRedirectURI('zitadel')"
                          readonly
                          class="bg-muted font-mono text-xs"
                        />
                        <Button
                          variant="outline"
                          size="icon"
                          aria-label="Copy redirect URI"
                          @click="copyToClipboard(getRedirectURI('zitadel'), 'zitadel-redirect')"
                        >
                          <Check v-if="copiedField === 'zitadel-redirect'" class="size-4 text-emerald-500" />
                          <Copy v-else class="size-4" />
                        </Button>
                      </div>
                      <p class="text-xs text-muted-foreground">
                        Add this URI to your Zitadel application's redirect settings
                      </p>
                    </div>
                  </div>
                </div>
              </CardContent>
            </Card>

            <!-- Save SSO button -->
            <div class="flex justify-end pt-2">
              <Button @click="handleSaveSSO" :disabled="savingSSO">
                <Loader2 v-if="savingSSO" class="mr-2 size-4 animate-spin" />
                Save SSO Settings
              </Button>
            </div>
          </div>
        </div>

        <!-- Integrations / Mattermost Settings -->
        <div class="mt-12">
          <div class="mb-4">
            <h2 class="text-xl font-semibold">Integrations</h2>
            <p class="text-sm text-muted-foreground">
              Configure external service integrations for notifications
            </p>
          </div>

          <Card>
            <CardContent class="pt-6">
              <div class="space-y-6">
                <div class="flex items-center justify-between">
                  <div class="flex items-center gap-3">
                    <MessageSquare class="size-5 text-muted-foreground" />
                    <div>
                      <p class="font-medium">Mattermost</p>
                      <p class="text-sm text-muted-foreground">
                        Send DM notifications when users are assigned tasks or mentioned
                      </p>
                    </div>
                  </div>
                  <Switch
                    :checked="mattermostForm.enabled"
                    @update:checked="mattermostForm.enabled = $event"
                  />
                </div>

                <div v-if="mattermostForm.enabled" class="space-y-4">
                  <div class="space-y-2">
                    <Label for="mm-server-url">Server URL</Label>
                    <Input
                      id="mm-server-url"
                      v-model="mattermostForm.server_url"
                      placeholder="https://mattermost.example.com"
                      :disabled="savingMattermost"
                    />
                    <p class="text-xs text-muted-foreground">
                      The base URL of your Mattermost instance
                    </p>
                  </div>
                  <div class="space-y-2">
                    <Label for="mm-bot-token">Bot Token</Label>
                    <Input
                      id="mm-bot-token"
                      v-model="mattermostForm.bot_token"
                      type="password"
                      placeholder="Enter bot access token"
                      :disabled="savingMattermost"
                    />
                    <p class="text-xs text-muted-foreground">
                      Create a bot account in Mattermost and use its access token
                    </p>
                  </div>
                  <div class="space-y-2">
                    <Label for="mm-app-url">App URL</Label>
                    <Input
                      id="mm-app-url"
                      v-model="mattermostForm.app_url"
                      placeholder="https://bureaucat.example.com"
                      :disabled="savingMattermost"
                    />
                    <p class="text-xs text-muted-foreground">
                      Used to build task links in Mattermost messages
                    </p>
                  </div>
                  <div class="flex items-center justify-between gap-4">
                    <div>
                      <Label for="mm-assistant">Assistant in Mattermost</Label>
                      <p class="text-xs text-muted-foreground">
                        Users can DM or @mention the bot to use the assistant. Requires the assistant to be enabled below.
                      </p>
                    </div>
                    <Switch
                      id="mm-assistant"
                      :checked="mattermostForm.assistant_enabled"
                      @update:checked="mattermostForm.assistant_enabled = $event"
                    />
                  </div>
                </div>

                <!-- Action buttons -->
                <div class="flex items-center justify-end gap-2 pt-2">
                  <Button
                    v-if="mattermostForm.enabled && mattermostLoaded"
                    variant="outline"
                    @click="handleTestMattermost"
                    :disabled="testingMattermost || savingMattermost"
                  >
                    <Loader2 v-if="testingMattermost" class="mr-2 size-4 animate-spin" />
                    Test Connection
                  </Button>
                  <Button @click="handleSaveMattermost" :disabled="savingMattermost">
                    <Loader2 v-if="savingMattermost" class="mr-2 size-4 animate-spin" />
                    Save Changes
                  </Button>
                </div>
              </div>
            </CardContent>
          </Card>
          <Card class="mt-4">
            <CardContent class="pt-6">
              <div class="space-y-6">
                <div class="flex items-center justify-between gap-4">
                  <div class="flex items-center gap-3">
                    <Mail class="size-5 shrink-0 text-muted-foreground" />
                    <div>
                      <p class="font-medium">Email (SMTP)</p>
                      <p class="text-sm text-muted-foreground">
                        Email users their notifications. Users opt in from their settings page.
                      </p>
                    </div>
                  </div>
                  <Switch
                    :checked="smtpForm.enabled"
                    @update:checked="smtpForm.enabled = $event"
                  />
                </div>

                <div v-if="smtpForm.enabled" class="space-y-4">
                  <div class="grid gap-4 sm:grid-cols-[1fr_8rem_10rem]">
                    <div class="space-y-2">
                      <Label for="smtp-host">Host</Label>
                      <Input
                        id="smtp-host"
                        v-model="smtpForm.host"
                        placeholder="smtp.example.com"
                        :disabled="savingSMTP"
                      />
                    </div>
                    <div class="space-y-2">
                      <Label for="smtp-port">Port</Label>
                      <Input
                        id="smtp-port"
                        v-model.number="smtpForm.port"
                        type="number"
                        min="1"
                        max="65535"
                        :disabled="savingSMTP"
                      />
                    </div>
                    <div class="space-y-2">
                      <Label for="smtp-tls">Encryption</Label>
                      <Select v-model="smtpForm.tls_mode" :disabled="savingSMTP">
                        <SelectTrigger id="smtp-tls" class="w-full">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="starttls">STARTTLS</SelectItem>
                          <SelectItem value="tls">TLS</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                  </div>
                  <p class="-mt-2 text-xs text-muted-foreground">
                    Usually STARTTLS on port 587, or TLS on port 465
                  </p>

                  <div class="grid gap-4 sm:grid-cols-2">
                    <div class="space-y-2">
                      <Label for="smtp-username">Username</Label>
                      <Input
                        id="smtp-username"
                        v-model="smtpForm.username"
                        autocomplete="off"
                        placeholder="Leave empty if no auth"
                        :disabled="savingSMTP"
                      />
                    </div>
                    <div class="space-y-2">
                      <Label for="smtp-password">Password</Label>
                      <Input
                        id="smtp-password"
                        v-model="smtpForm.password"
                        type="password"
                        autocomplete="new-password"
                        :disabled="savingSMTP || !smtpForm.username"
                      />
                    </div>
                  </div>

                  <div class="grid gap-4 sm:grid-cols-2">
                    <div class="space-y-2">
                      <Label for="smtp-from-address">From address</Label>
                      <Input
                        id="smtp-from-address"
                        v-model="smtpForm.from_address"
                        type="email"
                        placeholder="notifications@example.com"
                        :disabled="savingSMTP"
                      />
                    </div>
                    <div class="space-y-2">
                      <Label for="smtp-from-name">From name</Label>
                      <Input
                        id="smtp-from-name"
                        v-model="smtpForm.from_name"
                        placeholder="Bureaucat"
                        :disabled="savingSMTP"
                      />
                    </div>
                  </div>

                  <div class="space-y-2">
                    <Label for="smtp-app-url">App URL</Label>
                    <Input
                      id="smtp-app-url"
                      v-model="smtpForm.app_url"
                      placeholder="https://bureaucat.example.com"
                      :disabled="savingSMTP"
                    />
                    <p class="text-xs text-muted-foreground">
                      Used to build task links in emails
                    </p>
                  </div>

                  <div class="flex items-center justify-between gap-4">
                    <div>
                      <Label for="smtp-embed-logo">Embed logo</Label>
                      <p class="text-xs text-muted-foreground">
                        Attach the logo as a CID inline image in the email header. Some clients may list it as an attachment.
                      </p>
                    </div>
                    <Switch
                      id="smtp-embed-logo"
                      :checked="smtpForm.embed_logo"
                      :disabled="savingSMTP"
                      @update:checked="smtpForm.embed_logo = $event"
                    />
                  </div>
                </div>

                <div class="flex flex-wrap items-center justify-end gap-2 pt-2">
                  <Button
                    v-if="smtpForm.enabled && smtpLoaded"
                    variant="outline"
                    @click="openTestEmailDialog"
                    :disabled="savingSMTP"
                  >
                    Send Test Email
                  </Button>
                  <Button @click="handleSaveSMTP" :disabled="savingSMTP">
                    <Loader2 v-if="savingSMTP" class="mr-2 size-4 animate-spin" />
                    Save Changes
                  </Button>
                </div>
              </div>
            </CardContent>
          </Card>
          <Card class="mt-4">
            <CardContent class="pt-6">
              <div class="space-y-6">
                <div class="flex items-center justify-between gap-4">
                  <div class="flex items-center gap-3">
                    <Bot class="size-5 shrink-0 text-muted-foreground" />
                    <div>
                      <p class="font-medium">Assistant</p>
                      <p class="text-sm text-muted-foreground">
                        An LLM chat assistant that acts with each user's own permissions. Changes need the user's approval.
                      </p>
                    </div>
                  </div>
                  <Switch
                    :checked="assistantForm.enabled"
                    @update:checked="assistantForm.enabled = $event"
                  />
                </div>

                <div v-if="assistantForm.enabled" class="space-y-4">
                  <div class="grid gap-4 sm:grid-cols-[12rem_1fr]">
                    <div class="space-y-2">
                      <Label for="assistant-provider">Provider</Label>
                      <Select v-model="assistantForm.provider" :disabled="savingAssistant">
                        <SelectTrigger id="assistant-provider" class="w-full">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="anthropic">Anthropic</SelectItem>
                          <SelectItem value="openai">OpenAI</SelectItem>
                          <SelectItem value="openrouter">OpenRouter</SelectItem>
                          <SelectItem value="bedrock">AWS Bedrock</SelectItem>
                          <SelectItem value="openai_compatible">OpenAI-compatible</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                    <div class="space-y-2">
                      <Label for="assistant-model">Model</Label>
                      <Input
                        id="assistant-model"
                        v-model="assistantForm.model"
                        :placeholder="assistantModelPlaceholders[assistantForm.provider]"
                        :disabled="savingAssistant"
                      />
                    </div>
                  </div>

                  <div v-if="assistantForm.provider === 'bedrock'" class="space-y-2">
                    <Label for="assistant-region">AWS region</Label>
                    <Input
                      id="assistant-region"
                      v-model="assistantForm.aws_region"
                      placeholder="us-east-1"
                      :disabled="savingAssistant"
                    />
                    <p class="text-xs text-muted-foreground">
                      Credentials come from the server's AWS environment (IAM role or environment variables)
                    </p>
                  </div>
                  <div v-if="assistantForm.provider === 'openai_compatible'" class="space-y-2">
                    <Label for="assistant-base-url">Base URL</Label>
                    <Input
                      id="assistant-base-url"
                      v-model="assistantForm.base_url"
                      placeholder="http://localhost:11434/v1"
                      :disabled="savingAssistant"
                    />
                    <p class="text-xs text-muted-foreground">
                      Any endpoint that serves <code>/chat/completions</code> with tool calling, such as Ollama, vLLM or llama.cpp
                    </p>
                  </div>
                  <div v-if="assistantForm.provider !== 'bedrock'" class="space-y-2">
                    <Label for="assistant-key">
                      API key<span v-if="assistantForm.provider === 'openai_compatible'" class="text-muted-foreground"> (optional)</span>
                    </Label>
                    <Input
                      id="assistant-key"
                      v-model="assistantForm.api_key"
                      type="password"
                      autocomplete="new-password"
                      :disabled="savingAssistant"
                    />
                  </div>
                </div>

                <div class="flex flex-wrap items-center justify-end gap-2 pt-2">
                  <Button
                    v-if="assistantForm.enabled"
                    variant="outline"
                    @click="handleTestAssistant"
                    :disabled="testingAssistant || savingAssistant"
                  >
                    <Loader2 v-if="testingAssistant" class="mr-2 size-4 animate-spin" />
                    Test Saved Settings
                  </Button>
                  <Button @click="handleSaveAssistant" :disabled="savingAssistant">
                    <Loader2 v-if="savingAssistant" class="mr-2 size-4 animate-spin" />
                    Save Changes
                  </Button>
                </div>
              </div>
            </CardContent>
          </Card>
        </div>

        <Dialog v-model:open="showTestEmailDialog">
          <DialogContent class="sm:max-w-md">
            <DialogHeader>
              <DialogTitle>Send test email</DialogTitle>
              <DialogDescription>
                Uses the saved SMTP settings. Save any changes first.
              </DialogDescription>
            </DialogHeader>
            <form class="space-y-4" @submit.prevent="handleTestSMTP">
              <div class="space-y-2">
                <Label for="smtp-test-to">Recipient</Label>
                <Input
                  id="smtp-test-to"
                  v-model="testEmailTo"
                  type="email"
                  required
                  placeholder="user@example.com"
                  :disabled="testingSMTP"
                />
              </div>
              <div class="space-y-2">
                <Label for="smtp-test-template">Email</Label>
                <Select v-model="testEmailTemplate" :disabled="testingSMTP">
                  <SelectTrigger id="smtp-test-template" class="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem v-for="t in testEmailTemplates" :key="t.value" :value="t.value">
                      {{ t.label }}
                    </SelectItem>
                  </SelectContent>
                </Select>
                <p v-if="testEmailTemplate !== 'connection'" class="text-xs text-muted-foreground">
                  Sent exactly as users receive it, with you as the actor and a placeholder task (DEMO-1).
                </p>
              </div>
              <DialogFooter class="gap-2">
                <Button type="button" variant="outline" :disabled="testingSMTP" @click="showTestEmailDialog = false">
                  Cancel
                </Button>
                <Button type="submit" :disabled="testingSMTP || !testEmailTo.trim()">
                  <Loader2 v-if="testingSMTP" class="mr-2 size-4 animate-spin" />
                  Send
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        </Dialog>

        <!-- Feedback panel (links to the dedicated management page) -->
        <div class="mt-12">
          <div class="mb-4">
            <h2 class="text-xl font-semibold">Feedback</h2>
            <p class="text-sm text-muted-foreground">
              Review anonymous feedback sent to this instance and control whether
              users here can send feedback to bureaucat.org.
            </p>
          </div>

          <NuxtLink to="/admin/feedback" class="group block">
            <Card class="transition-all hover:border-foreground/20 hover:shadow-lg">
              <CardHeader>
                <div class="flex items-center justify-between">
                  <div class="flex items-center gap-3">
                    <div class="flex size-12 items-center justify-center rounded-lg bg-pink-500/10">
                      <MessageCircle class="size-6 text-pink-500" />
                    </div>
                    <div>
                      <CardTitle>Manage feedback</CardTitle>
                      <CardDescription>
                        View received feedback, toggle receiving, and control
                        outbound submissions.
                      </CardDescription>
                    </div>
                  </div>
                  <ArrowRight class="size-5 text-muted-foreground transition-transform group-hover:translate-x-1" />
                </div>
              </CardHeader>
            </Card>
          </NuxtLink>
        </div>
      </div>
    </main>
  </div>
</template>
