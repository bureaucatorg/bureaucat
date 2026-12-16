<script setup lang="ts">
import { Check, Copy, Eye, EyeOff, GitPullRequest, Loader2, Pencil, Plus, RefreshCw, Trash2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { GitConnection, GitProvider, Workspace } from "~/types";
import { GIT_PROVIDER_LABELS } from "~/types";

const props = defineProps<{ workspace: Workspace }>();

const { listConnections, updateConnection, rotateSecret, deleteConnection } = useGit();

const connections = ref<GitConnection[]>([]);
const loading = ref(true);
const dialogOpen = ref(false);
const editing = ref<GitConnection | null>(null);
const revealed = ref<Set<string>>(new Set());
const copied = ref<string | null>(null);
const confirmRotate = ref<GitConnection | null>(null);
const confirmDelete = ref<GitConnection | null>(null);
const signingFor = ref<GitConnection | null>(null);
const signingToken = ref("");
const confirmRemoveSigning = ref<GitConnection | null>(null);
const busy = ref(false);

const origin = computed(() => (import.meta.client ? window.location.origin : ""));

const SETUP: Record<GitProvider, string[]> = {
  github: [
    "Organization (or repository) → Settings → Webhooks → Add webhook.",
    "Payload URL: the webhook URL. Content type: application/json. Secret: the secret.",
    "Choose “Let me select individual events” and tick only Pull requests.",
    "Repositories under a personal account need a webhook each.",
  ],
  gitlab: [
    "Self-managed admins: Admin area → System hooks covers every project (free).",
    "Otherwise Group → Settings → Webhooks (Premium/Ultimate), or Project → Settings → Webhooks.",
    "URL: the webhook URL. Trigger: Merge request events only.",
    "GitLab 19.0+ (recommended): select Generate signing token, copy it (GitLab shows it once), save the webhook, then add the token here.",
    "Older GitLab, or no signing token option: paste the secret token shown here into Secret token.",
    "Switching an existing webhook: keep its secret token until the signing token is saved here, then clear it in GitLab.",
  ],
  gitea: [
    "Site administration → Integrations → System webhooks covers every repository; or Organization → Settings → Webhooks.",
    "Add a Gitea webhook. Target URL: the webhook URL. Content type: application/json. Secret: the secret.",
    "Trigger on custom events and tick Pull request.",
  ],
  forgejo: [
    "Site administration → Integrations → System webhooks covers every repository; or Organization → Settings → Webhooks.",
    "Add a Forgejo webhook. Target URL: the webhook URL. Content type: application/json. Secret: the secret.",
    "Trigger on custom events and tick Pull request.",
  ],
};

async function load() {
  loading.value = true;
  const result = await listConnections(props.workspace.workspace_key);
  loading.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to load connections");
    return;
  }
  connections.value = result.data;
}

function webhookURL(c: GitConnection): string {
  return `${origin.value}/api/v1/webhooks/git/${c.id}`;
}

async function copy(value: string, key: string) {
  try {
    await navigator.clipboard.writeText(value);
    copied.value = key;
    setTimeout(() => {
      if (copied.value === key) copied.value = null;
    }, 2000);
  } catch {
    toast.error("Copy failed");
  }
}

function toggleReveal(id: string) {
  const next = new Set(revealed.value);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  revealed.value = next;
}

function openCreate() {
  editing.value = null;
  dialogOpen.value = true;
}

function openEdit(c: GitConnection) {
  editing.value = c;
  dialogOpen.value = true;
}

function upsert(saved: GitConnection) {
  const i = connections.value.findIndex((c) => c.id === saved.id);
  if (i >= 0) connections.value.splice(i, 1, saved);
  else connections.value.push(saved);
}

async function doRotate() {
  const c = confirmRotate.value;
  if (!c) return;
  busy.value = true;
  const result = await rotateSecret(props.workspace.workspace_key, c.id);
  busy.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to rotate secret");
    return;
  }
  upsert(result.data);
  revealed.value = new Set([...revealed.value, c.id]);
  confirmRotate.value = null;
  toast.success("Secret rotated. Update it on the forge.");
}

function openSigning(c: GitConnection) {
  signingToken.value = "";
  signingFor.value = c;
}

async function setSigningToken(c: GitConnection, token: string) {
  busy.value = true;
  const result = await updateConnection(props.workspace.workspace_key, c.id, { signing_token: token });
  busy.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to update signing token");
    return;
  }
  upsert(result.data);
  signingFor.value = null;
  signingToken.value = "";
  confirmRemoveSigning.value = null;
  toast.success(token ? "Signing token saved" : "Signing token removed");
}

async function doDelete() {
  const c = confirmDelete.value;
  if (!c) return;
  busy.value = true;
  const result = await deleteConnection(props.workspace.workspace_key, c.id);
  busy.value = false;
  if (!result.success) {
    toast.error(result.error || "Failed to delete connection");
    return;
  }
  connections.value = connections.value.filter((x) => x.id !== c.id);
  confirmDelete.value = null;
  toast.success("Connection deleted");
}

function scopeLabel(c: GitConnection): string {
  const n = c.project_ids.length;
  if (c.project_scope === "only") return `${n} project${n === 1 ? "" : "s"}`;
  if (c.project_scope === "except") return `All projects except ${n}`;
  return "All projects";
}

function formatDate(value?: string): string {
  return value ? new Date(value).toLocaleString() : "Never";
}

watch(() => props.workspace.id, load, { immediate: true });
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div>
        <h3 class="font-semibold">Git</h3>
        <p class="max-w-2xl text-sm text-muted-foreground">
          Pull and merge requests from GitHub, GitLab, Gitea or Forgejo link to tasks whose key (e.g. DEVOP-129) is in
          the branch name, title or description. Auto-close is set per project in its settings.
        </p>
      </div>
      <Button size="sm" @click="openCreate">
        <Plus class="mr-1.5 size-4" />
        Add connection
      </Button>
    </div>

    <div v-if="loading" class="flex items-center justify-center py-10">
      <Loader2 class="size-6 animate-spin text-muted-foreground" />
    </div>

    <div
      v-else-if="!connections.length"
      class="flex flex-col items-center gap-2 rounded-lg border border-dashed py-10 text-center text-sm text-muted-foreground"
    >
      <GitPullRequest class="size-6" />
      No connections yet.
    </div>

    <template v-else>
      <Card v-for="c in connections" :key="c.id">
        <CardContent class="space-y-4 pt-6">
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <span class="font-medium">{{ c.name }}</span>
                <Badge variant="secondary">{{ GIT_PROVIDER_LABELS[c.provider] }}</Badge>
                <Badge variant="outline">{{ scopeLabel(c) }}</Badge>
              </div>
              <p class="mt-1 text-xs text-muted-foreground">Last delivery: {{ formatDate(c.last_delivery_at) }}</p>
            </div>
            <div class="flex items-center gap-1">
              <Button variant="ghost" size="icon" class="size-8" aria-label="Edit connection" @click="openEdit(c)">
                <Pencil class="size-4" />
              </Button>
              <Button
                v-if="!c.has_signing_token"
                variant="ghost"
                size="icon"
                class="size-8"
                aria-label="Rotate secret"
                @click="confirmRotate = c"
              >
                <RefreshCw class="size-4" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                class="size-8 text-destructive hover:text-destructive"
                aria-label="Delete connection"
                @click="confirmDelete = c"
              >
                <Trash2 class="size-4" />
              </Button>
            </div>
          </div>

          <div class="grid gap-3 md:grid-cols-2">
            <div class="min-w-0 space-y-1">
              <Label class="text-xs text-muted-foreground">Webhook URL</Label>
              <div class="flex items-center gap-1">
                <code class="min-w-0 flex-1 truncate rounded-md border bg-muted/50 px-2 py-1.5 text-xs">
                  {{ webhookURL(c) }}
                </code>
                <Button variant="ghost" size="icon" class="size-8 shrink-0" aria-label="Copy URL" @click="copy(webhookURL(c), `url-${c.id}`)">
                  <Check v-if="copied === `url-${c.id}`" class="size-4 text-emerald-500" />
                  <Copy v-else class="size-4" />
                </Button>
              </div>
            </div>
            <div v-if="c.has_signing_token" class="min-w-0 space-y-1">
              <Label class="text-xs text-muted-foreground">Signing token</Label>
              <div class="flex flex-wrap items-center gap-2">
                <Badge variant="secondary">
                  <Check class="size-3 text-emerald-500" />
                  Signed deliveries only
                </Badge>
                <Button variant="ghost" size="sm" @click="openSigning(c)">Replace</Button>
                <Button variant="ghost" size="sm" @click="confirmRemoveSigning = c">Remove</Button>
              </div>
            </div>
            <div v-else class="min-w-0 space-y-1">
              <Label class="text-xs text-muted-foreground">
                {{ c.provider === "gitlab" ? "Secret token" : "Secret" }}
              </Label>
              <div class="flex items-center gap-1">
                <code class="min-w-0 flex-1 truncate rounded-md border bg-muted/50 px-2 py-1.5 text-xs">
                  {{ revealed.has(c.id) ? c.secret : "•".repeat(24) }}
                </code>
                <Button
                  variant="ghost"
                  size="icon"
                  class="size-8 shrink-0"
                  :aria-label="revealed.has(c.id) ? 'Hide secret' : 'Show secret'"
                  @click="toggleReveal(c.id)"
                >
                  <EyeOff v-if="revealed.has(c.id)" class="size-4" />
                  <Eye v-else class="size-4" />
                </Button>
                <Button variant="ghost" size="icon" class="size-8 shrink-0" aria-label="Copy secret" @click="copy(c.secret, `secret-${c.id}`)">
                  <Check v-if="copied === `secret-${c.id}`" class="size-4 text-emerald-500" />
                  <Copy v-else class="size-4" />
                </Button>
              </div>
            </div>
          </div>

          <div
            v-if="c.provider === 'gitlab' && !c.has_signing_token"
            class="flex flex-wrap items-center justify-between gap-2 rounded-md border px-3 py-2"
          >
            <p class="text-sm text-muted-foreground">
              GitLab 19.0+ can sign deliveries, which is safer than the secret token.
            </p>
            <Button variant="outline" size="sm" @click="openSigning(c)">Add signing token</Button>
          </div>

          <Collapsible>
            <CollapsibleTrigger class="text-sm text-muted-foreground underline-offset-2 hover:text-foreground hover:underline">
              How to set this up on {{ GIT_PROVIDER_LABELS[c.provider] }}
            </CollapsibleTrigger>
            <CollapsibleContent>
              <ol class="mt-2 list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
                <li v-for="step in SETUP[c.provider]" :key="step">{{ step }}</li>
              </ol>
            </CollapsibleContent>
          </Collapsible>

          <div v-if="c.errors.length" class="space-y-2 border-t pt-3">
            <p class="text-sm font-medium">Recent delivery errors</p>
            <ul class="space-y-1.5">
              <li v-for="e in c.errors" :key="e.id" class="text-sm">
                <span class="text-muted-foreground">{{ formatDate(e.created_at) }}</span>
                <span v-if="e.event" class="font-mono text-xs"> {{ e.event }}</span>
                <span> · {{ e.message }}</span>
              </li>
            </ul>
          </div>
        </CardContent>
      </Card>
    </template>

    <GitConnectionDialog v-model:open="dialogOpen" :workspace="workspace" :connection="editing" @saved="upsert" />

    <Dialog :open="!!confirmRotate" @update:open="(v: boolean) => { if (!v) confirmRotate = null; }">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Rotate secret?</DialogTitle>
          <DialogDescription>
            Deliveries signed with the old secret will be rejected until you paste the new one into the forge.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" :disabled="busy" @click="confirmRotate = null">Cancel</Button>
          <Button :disabled="busy" @click="doRotate">
            <Loader2 v-if="busy" class="mr-2 size-4 animate-spin" />
            Rotate
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog :open="!!signingFor" @update:open="(v: boolean) => { if (!v) signingFor = null; }">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>GitLab signing token</DialogTitle>
          <DialogDescription>
            In the GitLab webhook, select Generate signing token, save the webhook, then paste the token here. Once
            saved, deliveries without a valid signature are rejected and the secret token is no longer accepted.
          </DialogDescription>
        </DialogHeader>
        <form class="space-y-5" @submit.prevent="signingFor && setSigningToken(signingFor, signingToken.trim())">
          <div class="space-y-2">
            <Label for="git-signing-token">Signing token</Label>
            <Input
              id="git-signing-token"
              v-model="signingToken"
              type="password"
              autocomplete="off"
              placeholder="whsec_..."
              required
            />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" :disabled="busy" @click="signingFor = null">Cancel</Button>
            <Button type="submit" :disabled="busy || !signingToken.trim()">
              <Loader2 v-if="busy" class="mr-2 size-4 animate-spin" />
              Save
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

    <Dialog :open="!!confirmRemoveSigning" @update:open="(v: boolean) => { if (!v) confirmRemoveSigning = null; }">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Remove signing token?</DialogTitle>
          <DialogDescription>
            Deliveries are checked against the secret token again, so it has to be set on the GitLab webhook.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" :disabled="busy" @click="confirmRemoveSigning = null">Cancel</Button>
          <Button :disabled="busy" @click="confirmRemoveSigning && setSigningToken(confirmRemoveSigning, '')">
            <Loader2 v-if="busy" class="mr-2 size-4 animate-spin" />
            Remove
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog :open="!!confirmDelete" @update:open="(v: boolean) => { if (!v) confirmDelete = null; }">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Delete connection?</DialogTitle>
          <DialogDescription>
            "{{ confirmDelete?.name }}" stops receiving events. Pull requests it already linked stay on their tasks
            but no longer update until another connection delivers them.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" :disabled="busy" @click="confirmDelete = null">Cancel</Button>
          <Button variant="destructive" :disabled="busy" @click="doDelete">
            <Loader2 v-if="busy" class="mr-2 size-4 animate-spin" />
            Delete
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
