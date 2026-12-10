<script setup lang="ts">
import { Users, Key, ArrowRight, Loader2, Upload, CheckCircle2, Copy, Check, MessageCircle, BarChart3, Trash2, Network } from "lucide-vue-next";
import { useEventListener } from "@vueuse/core";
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
  { title: "Users", description: "Accounts, roles and access", icon: Users, href: "/admin/model/users" },
  { title: "Sessions", description: "Active sign-in tokens", icon: Key, href: "/admin/model/tokens" },
  { title: "Stats", description: "Metrics and activity trends", icon: BarChart3, href: "/admin/stats" },
  { title: "Graph", description: "Tasks and their assignees", icon: Network, href: "/admin/graph" },
  { title: "Deleted projects", description: "Review and restore", icon: Trash2, href: "/admin/model/deleted-projects" },
  { title: "Feedback", description: "Received messages and sending", icon: MessageCircle, href: "/admin/feedback" },
];

const sections = [
  { id: "overview", label: "Overview" },
  { id: "general", label: "General" },
  { id: "authentication", label: "Authentication" },
  { id: "integrations", label: "Integrations" },
  { id: "data", label: "Data" },
] as const;

const activeSection = ref<string>(sections[0].id);

function updateActiveSection() {
  const atBottom = window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4;
  if (atBottom) {
    activeSection.value = sections[sections.length - 1].id;
    return;
  }
  let current: string = sections[0].id;
  for (const s of sections) {
    const el = document.getElementById(s.id);
    if (el && el.getBoundingClientRect().top <= 140) current = s.id;
  }
  activeSection.value = current;
}

function scrollToSection(id: string) {
  document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" });
  history.replaceState(history.state, "", `#${id}`);
}

useEventListener(window, "scroll", updateActiveSection, { passive: true });
onMounted(updateActiveSection);

const importStats = computed(() => {
  const r = importResult.value;
  if (!r) return [];
  return [
    { label: "Users created", value: r.users_created },
    { label: "Users skipped", value: r.users_skipped },
    { label: "Projects", value: r.projects_created },
    { label: "States", value: r.states_created },
    { label: "Labels", value: r.labels_created },
    { label: "Tasks", value: r.tasks_created },
    { label: "Assignees", value: r.assignees_linked },
    { label: "Labels linked", value: r.labels_assigned },
    { label: "Comments", value: r.comments_created },
  ];
});
</script>


<template>
  <AdminPage title="Admin" description="Manage users, access and instance-wide settings." :breadcrumb="false">
    <div class="lg:grid lg:grid-cols-[10rem_minmax(0,1fr)] lg:gap-10">
      <nav
        aria-label="Admin sections"
        class="sticky top-12 z-30 -mx-6 mb-6 flex gap-1 overflow-x-auto border-b bg-background/95 px-6 py-2 backdrop-blur lg:top-20 lg:mx-0 lg:mb-0 lg:flex-col lg:self-start lg:overflow-visible lg:border-0 lg:bg-transparent lg:p-0 lg:backdrop-blur-none"
      >
        <a
          v-for="s in sections"
          :key="s.id"
          :href="`#${s.id}`"
          :aria-current="activeSection === s.id ? 'true' : undefined"
          class="shrink-0 rounded-md px-2.5 py-1.5 text-sm transition-colors"
          :class="activeSection === s.id ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground hover:text-foreground'"
          @click.prevent="scrollToSection(s.id)"
        >
          {{ s.label }}
        </a>
      </nav>

      <div class="min-w-0 space-y-12">
        <section id="overview" class="scroll-mt-28 space-y-4 lg:scroll-mt-20">
          <h2 class="text-base font-semibold">Overview</h2>
          <div class="grid gap-px overflow-hidden rounded-lg border bg-border sm:grid-cols-2 xl:grid-cols-3">
            <NuxtLink
              v-for="model in adminModels"
              :key="model.title"
              :to="model.href"
              class="group flex items-center gap-3 bg-card px-4 py-3 transition-colors hover:bg-muted/50 focus-visible:bg-muted/50 focus-visible:outline-none"
            >
              <component :is="model.icon" class="size-4 shrink-0 text-muted-foreground transition-colors group-hover:text-foreground" />
              <div class="min-w-0 flex-1">
                <p class="text-sm font-medium">{{ model.title }}</p>
                <p class="truncate text-xs text-muted-foreground">{{ model.description }}</p>
              </div>
              <ArrowRight class="size-3.5 shrink-0 text-muted-foreground opacity-0 transition-all group-hover:translate-x-0.5 group-hover:opacity-100" />
            </NuxtLink>
          </div>
        </section>

        <section id="general" class="scroll-mt-28 space-y-4 lg:scroll-mt-20">
          <h2 class="text-base font-semibold">General</h2>

          <AdminSection title="Custom branding" description="Replace &quot;Bureaucat&quot; with your own name, logo and favicon.">
            <template #action>
              <Switch
                aria-label="Enable custom branding"
                :checked="brandingForm.enabled"
                @update:checked="brandingForm.enabled = $event"
              />
            </template>

            <div v-if="brandingForm.enabled" class="space-y-4">
              <div class="max-w-sm space-y-1.5">
                <Label for="app-name">Application name</Label>
                <Input
                  id="app-name"
                  v-model="brandingForm.app_name"
                  placeholder="Enter a custom name"
                  :disabled="savingBranding"
                />
              </div>

              <div class="grid gap-3 md:grid-cols-2">
                <div v-for="item in brandingAssets" :key="item.asset" class="flex items-center gap-3 rounded-md border p-2.5">
                  <div class="flex h-9 w-14 shrink-0 items-center justify-center rounded bg-muted">
                    <img v-if="assetUrl(item.asset)" :src="assetUrl(item.asset)!" alt="" class="max-h-7 max-w-12 object-contain" >
                    <span v-else class="text-[11px] text-muted-foreground">Default</span>
                  </div>
                  <div class="min-w-0 flex-1">
                    <p class="text-sm font-medium">{{ item.label }}</p>
                    <p class="text-xs text-muted-foreground">{{ item.hint }}</p>
                  </div>
                  <div class="flex shrink-0 items-center gap-1">
                    <Button
                      size="sm"
                      variant="outline"
                      :disabled="assetBusy !== null"
                      @click="pickBrandingFile(item.asset, item.accept)"
                    >
                      <Loader2 v-if="assetBusy === item.asset" class="size-3.5 animate-spin" />
                      Upload
                    </Button>
                    <Button
                      v-if="assetUrl(item.asset)"
                      size="icon-sm"
                      variant="ghost"
                      :aria-label="`Remove ${item.label.toLowerCase()}`"
                      :disabled="assetBusy !== null"
                      @click="runAssetAction(item.asset, () => removeBrandingAsset(item.asset))"
                    >
                      <Trash2 class="size-4" />
                    </Button>
                  </div>
                </div>
              </div>
              <input ref="brandingFileInput" type="file" class="hidden" @change="handleBrandingFile" >
            </div>

            <template #hint>
              <span v-if="brandingForm.enabled">Images save immediately and show while custom branding is on.</span>
            </template>
            <template #footer>
              <Button size="sm" :disabled="savingBranding" @click="handleSaveBranding">
                <Loader2 v-if="savingBranding" class="size-3.5 animate-spin" />
                Save
              </Button>
            </template>
          </AdminSection>

          <AdminSection
            title="Dashboard message"
            description="Shown to everyone below the dashboard greeting. Attach files to link them."
          >
            <TiptapEditor
              v-if="dashboardMessageLoaded"
              v-model="dashboardMessage"
              compact
              :disabled="savingDashboardMessage"
              :upload-handler="uploadFiles"
            />
            <template #hint>Leave empty to hide the message.</template>
            <template #footer>
              <Button size="sm" :disabled="savingDashboardMessage || !dashboardMessageLoaded" @click="handleSaveDashboardMessage">
                <Loader2 v-if="savingDashboardMessage" class="size-3.5 animate-spin" />
                Save
              </Button>
            </template>
          </AdminSection>

          <SearchSettingsCard />
          <UpdateCheckSettingsCard />
        </section>

        <section id="authentication" class="scroll-mt-28 space-y-4 lg:scroll-mt-20">
          <h2 class="text-base font-semibold">Authentication</h2>

          <AdminSection title="Public signups" description="Allow new users to create accounts from the signup page.">
            <template #action>
              <Switch
                aria-label="Allow public signups"
                :checked="signupSettings.enabled"
                :disabled="savingSignup"
                @update:checked="handleToggleSignup"
              />
            </template>
          </AdminSection>

          <NewUserDefaultsCard />

          <AdminSection title="Single sign-on" description="Let users sign in through an external identity provider.">
            <div class="divide-y rounded-md border">
              <div class="space-y-4 p-3 sm:p-4">
                <div class="flex items-center justify-between gap-4">
                  <div>
                    <p class="text-sm font-medium">Google</p>
                    <p class="text-xs text-muted-foreground">Sign in with a Google account</p>
                  </div>
                  <Switch
                    aria-label="Enable Google SSO"
                    :checked="ssoForm.google.enabled"
                    @update:checked="ssoForm.google.enabled = $event"
                  />
                </div>

                <div v-if="ssoForm.google.enabled" class="space-y-4">
                  <div class="grid gap-4 sm:grid-cols-2">
                    <div class="space-y-1.5">
                      <Label for="google-client-id">Client ID</Label>
                      <Input
                        id="google-client-id"
                        v-model="ssoForm.google.client_id"
                        placeholder="xxxx.apps.googleusercontent.com"
                        :disabled="savingSSO"
                      />
                    </div>
                    <div class="space-y-1.5">
                      <Label for="google-client-secret">Client secret</Label>
                      <Input
                        id="google-client-secret"
                        v-model="ssoForm.google.client_secret"
                        type="password"
                        placeholder="Enter client secret"
                        :disabled="savingSSO"
                      />
                    </div>
                  </div>
                  <div class="space-y-1.5">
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
                  <div class="space-y-1.5">
                    <Label for="google-redirect">Redirect URI</Label>
                    <div class="flex items-center gap-2">
                      <Input
                        id="google-redirect"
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
                      Add this URI to your Google Cloud Console OAuth credentials.
                    </p>
                  </div>
                </div>
              </div>

              <div class="space-y-4 p-3 sm:p-4">
                <div class="flex items-center justify-between gap-4">
                  <div>
                    <p class="text-sm font-medium">Zitadel (OIDC)</p>
                    <p class="text-xs text-muted-foreground">Sign in with a Zitadel identity provider</p>
                  </div>
                  <Switch
                    aria-label="Enable Zitadel SSO"
                    :checked="ssoForm.zitadel.enabled"
                    @update:checked="ssoForm.zitadel.enabled = $event"
                  />
                </div>

                <div v-if="ssoForm.zitadel.enabled" class="space-y-4">
                  <div class="space-y-1.5">
                    <Label for="zitadel-issuer">Issuer URL</Label>
                    <Input
                      id="zitadel-issuer"
                      v-model="ssoForm.zitadel.issuer_url"
                      placeholder="https://your-instance.zitadel.cloud"
                      :disabled="savingSSO"
                    />
                  </div>
                  <div class="grid gap-4 sm:grid-cols-2">
                    <div class="space-y-1.5">
                      <Label for="zitadel-client-id">Client ID</Label>
                      <Input
                        id="zitadel-client-id"
                        v-model="ssoForm.zitadel.client_id"
                        placeholder="Enter client ID"
                        :disabled="savingSSO"
                      />
                    </div>
                    <div class="space-y-1.5">
                      <Label for="zitadel-client-secret">Client secret</Label>
                      <Input
                        id="zitadel-client-secret"
                        v-model="ssoForm.zitadel.client_secret"
                        type="password"
                        placeholder="Enter client secret"
                        :disabled="savingSSO"
                      />
                    </div>
                  </div>
                  <div class="space-y-1.5">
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
                  <div class="space-y-1.5">
                    <Label for="zitadel-redirect">Redirect URI</Label>
                    <div class="flex items-center gap-2">
                      <Input
                        id="zitadel-redirect"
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
                      Add this URI to your Zitadel application's redirect settings.
                    </p>
                  </div>
                </div>
              </div>
            </div>

            <template #hint>Saves both providers.</template>
            <template #footer>
              <Button size="sm" :disabled="savingSSO" @click="handleSaveSSO">
                <Loader2 v-if="savingSSO" class="size-3.5 animate-spin" />
                Save
              </Button>
            </template>
          </AdminSection>

          <PATSettingsCard />
        </section>

        <section id="integrations" class="scroll-mt-28 space-y-4 lg:scroll-mt-20">
          <h2 class="text-base font-semibold">Integrations</h2>

          <AdminSection title="Mattermost" description="Send DM notifications when users are assigned tasks or mentioned.">
            <template #action>
              <Switch
                aria-label="Enable Mattermost"
                :checked="mattermostForm.enabled"
                @update:checked="mattermostForm.enabled = $event"
              />
            </template>

            <div v-if="mattermostForm.enabled" class="space-y-4">
              <div class="grid gap-4 sm:grid-cols-2">
                <div class="space-y-1.5">
                  <Label for="mm-server-url">Server URL</Label>
                  <Input
                    id="mm-server-url"
                    v-model="mattermostForm.server_url"
                    placeholder="https://mattermost.example.com"
                    :disabled="savingMattermost"
                  />
                  <p class="text-xs text-muted-foreground">The base URL of your Mattermost instance</p>
                </div>
                <div class="space-y-1.5">
                  <Label for="mm-app-url">App URL</Label>
                  <Input
                    id="mm-app-url"
                    v-model="mattermostForm.app_url"
                    placeholder="https://bureaucat.example.com"
                    :disabled="savingMattermost"
                  />
                  <p class="text-xs text-muted-foreground">Used to build task links in messages</p>
                </div>
              </div>
              <div class="space-y-1.5">
                <Label for="mm-bot-token">Bot token</Label>
                <Input
                  id="mm-bot-token"
                  v-model="mattermostForm.bot_token"
                  type="password"
                  placeholder="Enter bot access token"
                  :disabled="savingMattermost"
                />
                <p class="text-xs text-muted-foreground">Create a bot account in Mattermost and use its access token</p>
              </div>
              <div class="flex items-center justify-between gap-4 rounded-md border px-3 py-2.5">
                <div>
                  <Label for="mm-assistant">Assistant in Mattermost</Label>
                  <p class="mt-0.5 text-xs text-muted-foreground">
                    Users can DM or @mention the bot to use the assistant. Requires the assistant to be enabled.
                  </p>
                </div>
                <Switch
                  id="mm-assistant"
                  :checked="mattermostForm.assistant_enabled"
                  @update:checked="mattermostForm.assistant_enabled = $event"
                />
              </div>
            </div>

            <template #footer>
              <Button
                v-if="mattermostForm.enabled && mattermostLoaded"
                size="sm"
                variant="outline"
                :disabled="testingMattermost || savingMattermost"
                @click="handleTestMattermost"
              >
                <Loader2 v-if="testingMattermost" class="size-3.5 animate-spin" />
                Test connection
              </Button>
              <Button size="sm" :disabled="savingMattermost" @click="handleSaveMattermost">
                <Loader2 v-if="savingMattermost" class="size-3.5 animate-spin" />
                Save
              </Button>
            </template>
          </AdminSection>

          <AdminSection title="Email (SMTP)" description="Email users their notifications. Users opt in from their settings page.">
            <template #action>
              <Switch
                aria-label="Enable email notifications"
                :checked="smtpForm.enabled"
                @update:checked="smtpForm.enabled = $event"
              />
            </template>

            <div v-if="smtpForm.enabled" class="space-y-4">
              <div class="space-y-1.5">
                <div class="grid gap-4 sm:grid-cols-[1fr_7rem_9rem]">
                  <div class="space-y-1.5">
                    <Label for="smtp-host">Host</Label>
                    <Input
                      id="smtp-host"
                      v-model="smtpForm.host"
                      placeholder="smtp.example.com"
                      :disabled="savingSMTP"
                    />
                  </div>
                  <div class="space-y-1.5">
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
                  <div class="space-y-1.5">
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
                <p class="text-xs text-muted-foreground">Usually STARTTLS on port 587, or TLS on port 465</p>
              </div>

              <div class="grid gap-4 sm:grid-cols-2">
                <div class="space-y-1.5">
                  <Label for="smtp-username">Username</Label>
                  <Input
                    id="smtp-username"
                    v-model="smtpForm.username"
                    autocomplete="off"
                    placeholder="Leave empty if no auth"
                    :disabled="savingSMTP"
                  />
                </div>
                <div class="space-y-1.5">
                  <Label for="smtp-password">Password</Label>
                  <Input
                    id="smtp-password"
                    v-model="smtpForm.password"
                    type="password"
                    autocomplete="new-password"
                    :disabled="savingSMTP || !smtpForm.username"
                  />
                </div>
                <div class="space-y-1.5">
                  <Label for="smtp-from-address">From address</Label>
                  <Input
                    id="smtp-from-address"
                    v-model="smtpForm.from_address"
                    type="email"
                    placeholder="notifications@example.com"
                    :disabled="savingSMTP"
                  />
                </div>
                <div class="space-y-1.5">
                  <Label for="smtp-from-name">From name</Label>
                  <Input
                    id="smtp-from-name"
                    v-model="smtpForm.from_name"
                    placeholder="Bureaucat"
                    :disabled="savingSMTP"
                  />
                </div>
              </div>

              <div class="space-y-1.5">
                <Label for="smtp-app-url">App URL</Label>
                <Input
                  id="smtp-app-url"
                  v-model="smtpForm.app_url"
                  placeholder="https://bureaucat.example.com"
                  :disabled="savingSMTP"
                />
                <p class="text-xs text-muted-foreground">Used to build task links in emails</p>
              </div>

              <div class="flex items-center justify-between gap-4 rounded-md border px-3 py-2.5">
                <div>
                  <Label for="smtp-embed-logo">Embed logo</Label>
                  <p class="mt-0.5 text-xs text-muted-foreground">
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

            <template #footer>
              <Button
                v-if="smtpForm.enabled && smtpLoaded"
                size="sm"
                variant="outline"
                :disabled="savingSMTP"
                @click="openTestEmailDialog"
              >
                Send test email
              </Button>
              <Button size="sm" :disabled="savingSMTP" @click="handleSaveSMTP">
                <Loader2 v-if="savingSMTP" class="size-3.5 animate-spin" />
                Save
              </Button>
            </template>
          </AdminSection>

          <AdminSection
            title="Assistant"
            description="An LLM chat assistant that acts with each user's own permissions. Changes need the user's approval."
          >
            <template #action>
              <Switch
                aria-label="Enable assistant"
                :checked="assistantForm.enabled"
                @update:checked="assistantForm.enabled = $event"
              />
            </template>

            <div v-if="assistantForm.enabled" class="space-y-4">
              <div class="grid gap-4 sm:grid-cols-[12rem_1fr]">
                <div class="space-y-1.5">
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
                <div class="space-y-1.5">
                  <Label for="assistant-model">Model</Label>
                  <Input
                    id="assistant-model"
                    v-model="assistantForm.model"
                    :placeholder="assistantModelPlaceholders[assistantForm.provider]"
                    :disabled="savingAssistant"
                  />
                </div>
              </div>

              <div v-if="assistantForm.provider === 'bedrock'" class="space-y-1.5">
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
              <div v-if="assistantForm.provider === 'openai_compatible'" class="space-y-1.5">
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
              <div v-if="assistantForm.provider !== 'bedrock'" class="space-y-1.5">
                <Label for="assistant-key">
                  API key<span v-if="assistantForm.provider === 'openai_compatible'" class="font-normal text-muted-foreground"> (optional)</span>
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

            <template #hint>
              <span v-if="assistantForm.enabled">Test runs against the saved settings.</span>
            </template>
            <template #footer>
              <Button
                v-if="assistantForm.enabled"
                size="sm"
                variant="outline"
                :disabled="testingAssistant || savingAssistant"
                @click="handleTestAssistant"
              >
                <Loader2 v-if="testingAssistant" class="size-3.5 animate-spin" />
                Test
              </Button>
              <Button size="sm" :disabled="savingAssistant" @click="handleSaveAssistant">
                <Loader2 v-if="savingAssistant" class="size-3.5 animate-spin" />
                Save
              </Button>
            </template>
          </AdminSection>
        </section>

        <section id="data" class="scroll-mt-28 space-y-4 lg:scroll-mt-20">
          <h2 class="text-base font-semibold">Data</h2>

          <AdminSection
            title="Import from Plane"
            description="Upload a PostgreSQL dump to import projects, tasks, users and comments."
          >
            <input
              ref="fileInputRef"
              type="file"
              accept=".sql"
              aria-label="Plane database dump"
              class="block w-full cursor-pointer rounded-md border text-sm text-muted-foreground file:mr-3 file:h-9 file:cursor-pointer file:border-0 file:border-r file:bg-muted file:px-3 file:text-sm file:font-medium file:text-foreground hover:file:bg-muted/70"
              @change="handleFileSelect"
            >

            <div v-if="importResult" class="overflow-hidden rounded-md border">
              <div class="flex items-center gap-2 border-b px-3 py-2 text-sm font-medium">
                <CheckCircle2 class="size-4 text-emerald-500" />
                Import complete
              </div>
              <dl class="grid grid-cols-3 gap-px bg-border">
                <div v-for="stat in importStats" :key="stat.label" class="bg-card px-3 py-2">
                  <dt class="truncate text-xs text-muted-foreground">{{ stat.label }}</dt>
                  <dd class="text-sm font-medium tabular-nums">{{ stat.value }}</dd>
                </div>
              </dl>
            </div>

            <template #hint>
              <span v-if="selectedFile">{{ selectedFile.name }} · {{ (selectedFile.size / 1024 / 1024).toFixed(1) }} MB</span>
              <span v-else>Accepts a .sql dump file.</span>
            </template>
            <template #footer>
              <Button size="sm" :disabled="!selectedFile || importing" @click="handlePlaneImport">
                <Loader2 v-if="importing" class="size-3.5 animate-spin" />
                <Upload v-else class="size-3.5" />
                {{ importing ? 'Importing…' : 'Start import' }}
              </Button>
            </template>
          </AdminSection>
        </section>
      </div>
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
          <div class="space-y-1.5">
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
          <div class="space-y-1.5">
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
            <Button type="button" size="sm" variant="outline" :disabled="testingSMTP" @click="showTestEmailDialog = false">
              Cancel
            </Button>
            <Button type="submit" size="sm" :disabled="testingSMTP || !testEmailTo.trim()">
              <Loader2 v-if="testingSMTP" class="size-3.5 animate-spin" />
              Send
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  </AdminPage>
</template>
