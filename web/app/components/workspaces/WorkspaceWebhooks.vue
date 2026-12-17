<script setup lang="ts">
import { Check, Copy, Loader2, Pencil, Plus, RefreshCw, Trash2, Webhook as WebhookIcon } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Webhook, Workspace } from "~/types";
import { WEBHOOK_EVENTS } from "~/types";

const props = defineProps<{ workspace: Workspace }>();

const { listWebhooks, updateWebhook, deleteWebhook, rotateWebhookSecret, testWebhook } = useWebhooks();

const webhooks = ref<Webhook[]>([]);
const loading = ref(true);
const dialogOpen = ref(false);
const editing = ref<Webhook | null>(null);
const deliveriesOpen = ref(false);
const deliveriesFor = ref<Webhook | null>(null);
const confirmRotate = ref<Webhook | null>(null);
const confirmDelete = ref<Webhook | null>(null);
const newSecret = ref("");
const copied = ref(false);
const busy = ref(false);
const testing = ref<string | null>(null);
const toggling = ref<string | null>(null);

async function load() {
  loading.value = true;
  const result = await listWebhooks(props.workspace.workspace_key);
  loading.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to load webhooks");
    return;
  }
  webhooks.value = result.data;
}

function openDialog(w: Webhook | null) {
  editing.value = w;
  dialogOpen.value = true;
}

function openDeliveries(w: Webhook) {
  deliveriesFor.value = w;
  deliveriesOpen.value = true;
}

function upsert(saved: Webhook) {
  const { secret, ...webhook } = saved;
  const i = webhooks.value.findIndex((w) => w.id === webhook.id);
  if (i >= 0) webhooks.value.splice(i, 1, webhook);
  else webhooks.value.push(webhook);
  if (secret) {
    copied.value = false;
    newSecret.value = secret;
  }
}

async function copySecret() {
  try {
    await navigator.clipboard.writeText(newSecret.value);
    copied.value = true;
  } catch {
    toast.error("Copy failed");
  }
}

async function toggleEnabled(w: Webhook, enabled: boolean) {
  toggling.value = w.id;
  const result = await updateWebhook(props.workspace.workspace_key, w.id, { enabled });
  toggling.value = null;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to update webhook");
    return;
  }
  upsert(result.data);
}

async function sendTest(w: Webhook) {
  testing.value = w.id;
  const result = await testWebhook(props.workspace.workspace_key, w.id);
  testing.value = null;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to send test event");
    return;
  }
  if (result.data.error) toast.error(`Test failed: ${result.data.error}`);
  else toast.success(`Endpoint answered HTTP ${result.data.status_code} in ${result.data.duration_ms} ms`);
}

async function doRotate() {
  const w = confirmRotate.value;
  if (!w) return;
  busy.value = true;
  const result = await rotateWebhookSecret(props.workspace.workspace_key, w.id);
  busy.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to rotate secret");
    return;
  }
  confirmRotate.value = null;
  upsert(result.data);
}

async function doDelete() {
  const w = confirmDelete.value;
  if (!w) return;
  busy.value = true;
  const result = await deleteWebhook(props.workspace.workspace_key, w.id);
  busy.value = false;
  if (!result.success) {
    toast.error(result.error || "Failed to delete webhook");
    return;
  }
  webhooks.value = webhooks.value.filter((x) => x.id !== w.id);
  confirmDelete.value = null;
  toast.success("Webhook deleted");
}

function eventsLabel(w: Webhook): string {
  if (w.events.length === WEBHOOK_EVENTS.length) return "All events";
  return `${w.events.length} event${w.events.length === 1 ? "" : "s"}`;
}

function scopeLabel(w: Webhook): string {
  const n = w.project_ids.length;
  if (w.project_scope === "only") return `${n} project${n === 1 ? "" : "s"}`;
  if (w.project_scope === "except") return `All projects except ${n}`;
  return "All projects";
}

watch(() => props.workspace.id, load, { immediate: true });
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div>
        <h3 class="font-semibold">Webhooks</h3>
        <p class="max-w-2xl text-sm text-muted-foreground">
          Send task and comment events from this workspace to other systems as signed HTTP requests.
        </p>
      </div>
      <Button size="sm" @click="openDialog(null)">
        <Plus class="mr-1.5 size-4" />
        Add webhook
      </Button>
    </div>

    <div v-if="loading" class="flex items-center justify-center py-10">
      <Loader2 class="size-6 animate-spin text-muted-foreground" />
    </div>

    <div
      v-else-if="!webhooks.length"
      class="flex flex-col items-center gap-2 rounded-lg border border-dashed py-10 text-center text-sm text-muted-foreground"
    >
      <WebhookIcon class="size-6" />
      No webhooks yet.
    </div>

    <template v-else>
      <Card v-for="w in webhooks" :key="w.id">
        <CardContent class="space-y-4 pt-6">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0 space-y-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="font-medium">{{ w.name }}</span>
                <Badge variant="secondary" :title="w.events.join(', ')">{{ eventsLabel(w) }}</Badge>
                <Badge variant="outline">{{ scopeLabel(w) }}</Badge>
              </div>
              <p class="truncate font-mono text-xs text-muted-foreground" :title="w.url">{{ w.url }}</p>
            </div>
            <Switch
              :aria-label="`Enable ${w.name}`"
              :checked="w.enabled"
              :disabled="toggling === w.id"
              @update:checked="toggleEnabled(w, $event)"
            />
          </div>

          <p v-if="w.disabled_reason" class="break-words text-sm text-destructive">{{ w.disabled_reason }}</p>
          <p v-else-if="w.enabled && w.failing_since" class="text-sm text-amber-600 dark:text-amber-500">
            Failing since {{ new Date(w.failing_since).toLocaleString() }}. It turns off after 3 days of failures.
          </p>

          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap gap-2">
              <Button variant="outline" size="sm" @click="openDeliveries(w)">Deliveries</Button>
              <Button variant="outline" size="sm" :disabled="testing === w.id" @click="sendTest(w)">
                <Loader2 v-if="testing === w.id" class="mr-1.5 size-3.5 animate-spin" />
                Send test
              </Button>
            </div>
            <div class="flex items-center gap-1">
              <Button variant="ghost" size="icon" class="size-8" aria-label="Edit webhook" @click="openDialog(w)">
                <Pencil class="size-4" />
              </Button>
              <Button variant="ghost" size="icon" class="size-8" aria-label="Rotate secret" @click="confirmRotate = w">
                <RefreshCw class="size-4" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                class="size-8 text-destructive hover:text-destructive"
                aria-label="Delete webhook"
                @click="confirmDelete = w"
              >
                <Trash2 class="size-4" />
              </Button>
            </div>
          </div>
        </CardContent>
      </Card>
    </template>

    <WebhookDialog v-model:open="dialogOpen" :workspace="workspace" :webhook="editing" @saved="upsert" />
    <WebhookDeliveriesDialog v-model:open="deliveriesOpen" :workspace="workspace" :webhook="deliveriesFor" />

    <Dialog :open="!!newSecret" @update:open="(v: boolean) => { if (!v) newSecret = ''; }">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Signing secret</DialogTitle>
          <DialogDescription>
            Copy it now: it won't be shown again. Use it to check the webhook-signature header, in the Standard
            Webhooks format.
          </DialogDescription>
        </DialogHeader>
        <div class="flex items-center gap-1">
          <code class="min-w-0 flex-1 break-all rounded-md border bg-muted/50 px-2 py-1.5 text-xs">{{ newSecret }}</code>
          <Button variant="ghost" size="icon" class="size-8 shrink-0" aria-label="Copy secret" @click="copySecret">
            <Check v-if="copied" class="size-4 text-emerald-500" />
            <Copy v-else class="size-4" />
          </Button>
        </div>
        <DialogFooter>
          <Button @click="newSecret = ''">Done</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog :open="!!confirmRotate" @update:open="(v: boolean) => { if (!v) confirmRotate = null; }">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Rotate secret?</DialogTitle>
          <DialogDescription>
            Requests are signed with both the old and the new secret for 24 hours, then only with the new one.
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

    <Dialog :open="!!confirmDelete" @update:open="(v: boolean) => { if (!v) confirmDelete = null; }">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Delete webhook?</DialogTitle>
          <DialogDescription>
            "{{ confirmDelete?.name }}" stops receiving events. Its pending deliveries and history are deleted too.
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
