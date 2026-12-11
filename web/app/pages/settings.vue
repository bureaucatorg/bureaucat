<script setup lang="ts">
import { Key, Bell, Trash2, Loader2, Plus, Copy, Check, Eye, EyeOff, CalendarIcon, Clock, Plug, FileCode, Pencil } from "lucide-vue-next";
import { PAT_CATEGORIES, PAT_PROJECT_CATEGORIES } from "~/composables/usePAT";
import type { PAToken } from "~/composables/usePAT";

definePageMeta({
  middleware: ["auth"],
});

useSeoMeta({ title: "Settings" });

const { listTokens, deleteToken } = usePAT();

const tokens = ref<PAToken[]>([]);
const maxLifetimeDays = ref<number | null>(null);
const loading = ref(true);
const error = ref<string | null>(null);

const showGrantDialog = ref(false);
const editingToken = ref<PAToken | null>(null);

const showCreatedDialog = ref(false);
const createdToken = ref<string | null>(null);
const copied = ref(false);
const tokenRevealed = ref(true);

const showDeleteDialog = ref(false);
const deleteLoading = ref(false);
const tokenToDelete = ref<PAToken | null>(null);

async function fetchTokens() {
  loading.value = true;
  error.value = null;
  const result = await listTokens();
  if (result.success && result.data) {
    tokens.value = result.data.tokens || [];
    maxLifetimeDays.value = result.data.max_lifetime_days;
  } else {
    error.value = result.error || "Failed to fetch tokens";
  }
  loading.value = false;
}

function openCreate() {
  editingToken.value = null;
  showGrantDialog.value = true;
}

function openEdit(token: PAToken) {
  editingToken.value = token;
  showGrantDialog.value = true;
}

async function onTokenSaved(token: PAToken) {
  if (token.token) {
    createdToken.value = token.token;
    copied.value = false;
    tokenRevealed.value = true;
    showCreatedDialog.value = true;
  }
  await fetchTokens();
}

function permissionSummary(token: PAToken) {
  return PAT_CATEGORIES.filter((c) => token.permissions[c.key] && token.permissions[c.key] !== "none").map((c) => ({
    key: c.key,
    label: c.label,
    write: token.permissions[c.key] === "write",
  }));
}

function projectSummary(token: PAToken) {
  if (token.project_access === "all") return "All projects";
  if (!token.projects.length) return "No projects";
  return token.projects
    .map((p) => {
      const granted = PAT_PROJECT_CATEGORIES.filter((c) => p.permissions?.[c.key] && p.permissions[c.key] !== "none");
      return `${p.project_key}: ${granted.map((c) => `${c.label} ${p.permissions?.[c.key] === "write" ? "RW" : "R"}`).join(", ")}`;
    })
    .join(" · ");
}

function confirmDelete(token: PAToken) {
  tokenToDelete.value = token;
  showDeleteDialog.value = true;
}

async function handleDelete() {
  if (!tokenToDelete.value) return;

  deleteLoading.value = true;
  const result = await deleteToken(tokenToDelete.value.id);
  deleteLoading.value = false;

  if (result.success) {
    showDeleteDialog.value = false;
    tokenToDelete.value = null;
    await fetchTokens();
  } else {
    error.value = result.error || "Failed to delete token";
  }
}

async function copyToken() {
  if (!createdToken.value) return;
  try {
    await navigator.clipboard.writeText(createdToken.value);
    copied.value = true;
    setTimeout(() => (copied.value = false), 2000);
  } catch {
    // fallback: select the text
  }
}

function formatDate(dateStr: string | null) {
  if (!dateStr) return "-";
  const d = new Date(dateStr);
  const day = String(d.getDate()).padStart(2, "0");
  const month = String(d.getMonth() + 1).padStart(2, "0");
  const year = d.getFullYear();
  const hours = String(d.getHours()).padStart(2, "0");
  const minutes = String(d.getMinutes()).padStart(2, "0");
  return `${day}-${month}-${year} ${hours}:${minutes}`;
}

function isExpired(dateStr: string | null) {
  if (!dateStr) return false;
  return new Date(dateStr) < new Date();
}

const { fetchNotificationSettings, updateEmailNotifications } = useNotifications();
const emailEnabled = ref(false);
const emailAvailable = ref(false);
const emailSaving = ref(false);

async function loadNotificationSettings() {
  const result = await fetchNotificationSettings();
  if (result.success && result.data) {
    emailEnabled.value = result.data.email_enabled;
    emailAvailable.value = result.data.email_available;
  }
}

async function toggleEmailNotifications(enabled: boolean) {
  emailSaving.value = true;
  const result = await updateEmailNotifications(enabled);
  emailSaving.value = false;
  if (result.success) {
    emailEnabled.value = enabled;
  } else {
    error.value = "Failed to update email notifications";
  }
}

onMounted(() => {
  fetchTokens();
  loadNotificationSettings();
});
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <Navbar />

    <main id="main-content" class="flex-1">
      <div class="mx-auto max-w-7xl px-6 py-12">
        <div class="mb-8">
          <h1 class="text-3xl font-bold tracking-tight">Settings</h1>
          <p class="mt-2 text-muted-foreground">
            Manage your account settings
          </p>
        </div>

        <div class="grid gap-12 lg:grid-cols-2 lg:items-start">
          <div class="min-w-0">
            <!-- Notifications Section -->
            <div class="mb-12">
              <div class="mb-4">
                <h2 class="flex items-center gap-2 text-lg font-semibold">
                  <Bell class="size-5" />
                  Notifications
                </h2>
              </div>
              <Card>
                <CardContent class="flex items-center justify-between gap-4">
                  <div>
                    <p class="font-medium">Email notifications</p>
                    <p class="text-sm text-muted-foreground">
                      <template v-if="emailAvailable">
                        Receive your notifications by email. Activity on a task within 15 minutes is batched into one email, which is skipped if you have already read it here.
                      </template>
                      <template v-else>
                        Email is not configured on this instance yet. Ask an admin to set it up.
                      </template>
                    </p>
                  </div>
                  <Switch
                    :checked="emailEnabled"
                    :disabled="emailSaving || (!emailAvailable && !emailEnabled)"
                    aria-label="Email notifications"
                    @update:checked="toggleEmailNotifications"
                  />
                </CardContent>
              </Card>
            </div>

            <!-- Personal Access Tokens Section -->
            <div>
              <div class="mb-4 flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                <div>
                  <h2 class="flex items-center gap-2 text-lg font-semibold">
                    <Key class="size-5" />
                    Personal Access Tokens
                  </h2>
                  <p class="mt-1 text-sm text-muted-foreground">
                    Tokens authenticate API, CLI and MCP requests. Grant each one only the permissions and projects it needs; you can change them anytime.
                  </p>
                </div>
                <Button class="shrink-0" @click="openCreate">
                  <Plus class="mr-2 size-4" />
                  New token
                </Button>
              </div>

              <div v-if="error" role="alert" class="mb-4 rounded-md bg-destructive/10 p-3 text-sm text-destructive">
                {{ error }}
              </div>

              <div v-if="loading" class="flex items-center justify-center py-12">
                <Loader2 class="size-6 animate-spin text-muted-foreground" />
              </div>

              <div
                v-else-if="tokens.length === 0"
                class="flex flex-col items-center justify-center rounded-lg border border-dashed py-12"
              >
                <div class="flex size-12 items-center justify-center rounded-full bg-muted">
                  <Key class="size-6 text-muted-foreground" />
                </div>
                <p class="mt-3 text-sm text-muted-foreground">No tokens yet</p>
                <p class="mt-1 text-xs text-muted-foreground/70">Create one to get started</p>
              </div>

              <div v-else class="space-y-3">
                <div
                  v-for="token in tokens"
                  :key="token.id"
                  class="group flex items-start justify-between gap-2 rounded-lg border bg-card px-4 py-3 transition-colors hover:bg-muted/50"
                >
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center gap-2">
                      <Key class="size-3.5 shrink-0 text-muted-foreground" />
                      <span class="truncate text-sm font-medium">{{ token.name }}</span>
                      <span
                        v-if="token.expires_at && isExpired(token.expires_at)"
                        class="rounded-full bg-destructive/10 px-2 py-0.5 text-[10px] font-medium text-destructive"
                      >
                        Expired
                      </span>
                    </div>
                    <p class="mt-1.5 truncate text-xs text-muted-foreground" :title="projectSummary(token)">
                      {{ projectSummary(token) }}
                    </p>
                    <div class="mt-1.5 flex flex-wrap gap-1">
                      <span
                        v-for="perm in permissionSummary(token)"
                        :key="perm.key"
                        :class="[
                          'rounded-full px-2 py-0.5 text-[10px] font-medium',
                          perm.write
                            ? 'bg-amber-500/15 text-amber-700 dark:text-amber-400'
                            : 'bg-muted text-muted-foreground',
                        ]"
                      >
                        {{ perm.label }} · {{ perm.write ? "RW" : "R" }}
                      </span>
                    </div>
                    <div class="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                      <span class="flex items-center gap-1">
                        <CalendarIcon class="size-3" />
                        Created {{ formatDate(token.created_at) }}
                      </span>
                      <span v-if="token.last_used_at" class="flex items-center gap-1">
                        <Clock class="size-3" />
                        Last used {{ formatDate(token.last_used_at) }}
                      </span>
                      <span v-else class="flex items-center gap-1">
                        <Clock class="size-3" />
                        Never used
                      </span>
                      <span v-if="token.expires_at && !isExpired(token.expires_at)" class="flex items-center gap-1">
                        Expires {{ formatDate(token.expires_at) }}
                      </span>
                      <span v-else-if="!token.expires_at" class="flex items-center gap-1">
                        No expiry
                      </span>
                    </div>
                  </div>
                  <div class="flex shrink-0 gap-1 transition-opacity sm:opacity-0 sm:group-hover:opacity-100 sm:group-focus-within:opacity-100">
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label="Edit token permissions"
                      class="text-muted-foreground hover:text-foreground"
                      @click="openEdit(token)"
                    >
                      <Pencil class="size-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label="Delete token"
                      class="text-muted-foreground hover:text-destructive"
                      @click="confirmDelete(token)"
                    >
                      <Trash2 class="size-4" />
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="min-w-0 space-y-12">
            <!-- MCP Section -->
            <div>
              <div class="mb-4">
                <h2 class="flex items-center gap-2 text-lg font-semibold">
                  <Plug class="size-5" />
                  MCP Server
                </h2>
                <p class="mt-1 text-sm text-muted-foreground">
                  Connect AI coding agents to Bureaucat over the Model Context Protocol. They can read and update your projects and tasks as you, with the permissions of the token you use.
                </p>
              </div>
              <McpSetup />
            </div>

            <!-- API Skill Section -->
            <div>
              <div class="mb-4">
                <h2 class="flex items-center gap-2 text-lg font-semibold">
                  <FileCode class="size-5" />
                  Use the API from your agent
                </h2>
                <p class="mt-1 text-sm text-muted-foreground">
                  No MCP needed: agents that can run shell commands can call the REST API directly with a token.
                </p>
              </div>
              <ApiSkill />
            </div>
          </div>
        </div>

        <TokenGrantDialog
          v-model:open="showGrantDialog"
          :token="editingToken"
          :max-lifetime-days="maxLifetimeDays"
          @saved="onTokenSaved"
        />

        <!-- Token Created Dialog -->
        <Dialog v-model:open="showCreatedDialog">
          <DialogContent class="sm:max-w-lg">
            <DialogHeader>
              <DialogTitle>Token Created</DialogTitle>
              <DialogDescription>
                Copy your token now. You won't be able to see it again.
              </DialogDescription>
            </DialogHeader>
            <div class="space-y-3">
              <div class="flex items-center gap-2">
                <div class="relative flex-1">
                  <Input
                    :model-value="tokenRevealed ? createdToken || '' : '***************'"
                    readonly
                    class="pr-10 font-mono text-sm"
                  />
                  <button
                    type="button"
                    class="absolute right-2 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
                    @click="tokenRevealed = !tokenRevealed"
                  >
                    <EyeOff v-if="tokenRevealed" class="size-4" />
                    <Eye v-else class="size-4" />
                  </button>
                </div>
                <Button variant="outline" size="icon" @click="copyToken" :title="copied ? 'Copied!' : 'Copy to clipboard'">
                  <Check v-if="copied" class="size-4 text-green-500" />
                  <Copy v-else class="size-4" />
                </Button>
              </div>
              <p class="text-xs text-amber-600 dark:text-amber-400">
                Make sure to copy the token. It will not be shown again.
              </p>
            </div>
            <DialogFooter>
              <Button @click="showCreatedDialog = false">Done</Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <!-- Delete Confirmation Dialog -->
        <Dialog v-model:open="showDeleteDialog">
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Delete Token</DialogTitle>
              <DialogDescription>
                Are you sure you want to delete "{{ tokenToDelete?.name }}"?
                Any applications using this token will no longer be able to authenticate.
              </DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" :disabled="deleteLoading" @click="showDeleteDialog = false">
                Cancel
              </Button>
              <Button variant="destructive" :disabled="deleteLoading" @click="handleDelete">
                <Loader2 v-if="deleteLoading" class="mr-2 size-4 animate-spin" />
                Delete
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </div>
    </main>
  </div>
</template>
