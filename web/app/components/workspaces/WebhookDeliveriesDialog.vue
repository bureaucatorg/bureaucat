<script setup lang="ts">
import { Loader2, RefreshCw } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Webhook, WebhookDelivery, WebhookDeliveryStatus, Workspace } from "~/types";

const PER_PAGE = 20;

const props = defineProps<{ workspace: Workspace; webhook: Webhook | null }>();
const open = defineModel<boolean>("open", { required: true });

const { listDeliveries, redeliver } = useWebhooks();

const deliveries = ref<WebhookDelivery[]>([]);
const total = ref(0);
const page = ref(1);
const loading = ref(false);
const redelivering = ref<string | null>(null);

const pages = computed(() => Math.max(1, Math.ceil(total.value / PER_PAGE)));

const STATUS: Record<WebhookDeliveryStatus, { label: string; variant: "secondary" | "outline" | "destructive" }> = {
  pending: { label: "Pending", variant: "outline" },
  succeeded: { label: "Delivered", variant: "secondary" },
  failed: { label: "Failed", variant: "destructive" },
};

async function load(target = page.value) {
  if (!props.webhook) return;
  loading.value = true;
  const result = await listDeliveries(props.workspace.workspace_key, props.webhook.id, target, PER_PAGE);
  loading.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to load deliveries");
    return;
  }
  deliveries.value = result.data.deliveries;
  total.value = result.data.total;
  page.value = target;
}

async function handleRedeliver(d: WebhookDelivery) {
  if (!props.webhook) return;
  redelivering.value = d.id;
  const result = await redeliver(props.workspace.workspace_key, props.webhook.id, d.id);
  redelivering.value = null;
  if (!result.success) {
    toast.error(result.error || "Failed to redeliver");
    return;
  }
  toast.success("Queued for delivery");
  await load();
}

function detail(d: WebhookDelivery): string {
  const parts = [`${d.attempts} attempt${d.attempts === 1 ? "" : "s"}`];
  if (d.last_status_code) parts.push(`HTTP ${d.last_status_code}`);
  if (d.last_duration_ms !== undefined) parts.push(`${d.last_duration_ms} ms`);
  if (d.status === "pending" && d.attempts > 0 && d.next_attempt_at) {
    parts.push(`next try ${new Date(d.next_attempt_at).toLocaleString()}`);
  }
  return parts.join(" · ");
}

watch(open, (value) => {
  if (!value) return;
  deliveries.value = [];
  total.value = 0;
  load(1);
});
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>Deliveries</DialogTitle>
        <DialogDescription>Events sent to "{{ webhook?.name }}" in the last 7 days.</DialogDescription>
      </DialogHeader>

      <div v-if="loading && !deliveries.length" class="flex justify-center py-10">
        <Loader2 class="size-6 animate-spin text-muted-foreground" />
      </div>
      <p v-else-if="!deliveries.length" class="py-10 text-center text-sm text-muted-foreground">Nothing sent yet.</p>

      <ul v-else class="divide-y rounded-lg border">
        <li v-for="d in deliveries" :key="d.id" class="flex items-start justify-between gap-3 px-3 py-2.5">
          <div class="min-w-0 space-y-1">
            <div class="flex flex-wrap items-center gap-2">
              <Badge :variant="STATUS[d.status].variant">{{ STATUS[d.status].label }}</Badge>
              <span class="font-mono text-xs">{{ d.event_type }}</span>
              <span v-if="d.task_key" class="font-mono text-xs text-muted-foreground">{{ d.task_key }}</span>
            </div>
            <p class="text-xs text-muted-foreground">{{ new Date(d.created_at).toLocaleString() }} · {{ detail(d) }}</p>
            <p v-if="d.last_error" class="break-words text-xs text-destructive">{{ d.last_error }}</p>
          </div>
          <Button
            v-if="d.status !== 'pending'"
            variant="ghost"
            size="sm"
            class="shrink-0"
            :disabled="!webhook?.enabled || redelivering === d.id"
            @click="handleRedeliver(d)"
          >
            <Loader2 v-if="redelivering === d.id" class="size-3.5 animate-spin" />
            Redeliver
          </Button>
        </li>
      </ul>

      <DialogFooter class="flex-row items-center justify-between sm:justify-between">
        <Button variant="ghost" size="sm" :disabled="loading" @click="load()">
          <RefreshCw class="mr-1.5 size-3.5" :class="loading ? 'animate-spin' : ''" />
          Refresh
        </Button>
        <div v-if="pages > 1" class="flex items-center gap-2 text-sm">
          <Button variant="outline" size="sm" :disabled="loading || page <= 1" @click="load(page - 1)">Previous</Button>
          <span class="text-muted-foreground">{{ page }} / {{ pages }}</span>
          <Button variant="outline" size="sm" :disabled="loading || page >= pages" @click="load(page + 1)">Next</Button>
        </div>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
