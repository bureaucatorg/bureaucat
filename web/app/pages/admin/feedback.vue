<script setup lang="ts">
import { Loader2, ChevronLeft, ChevronRight, Trash2, Inbox } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { FeedbackItem } from "~/composables/useFeedback";
import type { FeedbackSettings } from "~/composables/useSettings";

definePageMeta({
  middleware: ["admin"],
});

useSeoMeta({ title: "Feedback" });

const { list, remove } = useFeedback();
const { fetchFeedbackSettings, updateFeedbackSettings } = useSettings();

const items = ref<FeedbackItem[]>([]);
const total = ref(0);
const page = ref(1);
const perPage = ref(50);
const totalPages = ref(1);
const loading = ref(true);
const settingsLoading = ref(true);
const savingReceive = ref(false);
const savingSend = ref(false);

const settings = ref<FeedbackSettings>({
  receive_enabled: false,
  send_to_main_enabled: false,
  store_sent_locally: true,
});
const savingStore = ref(false);

async function loadList(p = page.value) {
  loading.value = true;
  const res = await list(p, perPage.value);
  if (res.success && res.data) {
    items.value = res.data.items;
    total.value = res.data.total;
    page.value = res.data.page;
    totalPages.value = res.data.total_pages;
  } else if (res.error) {
    toast.error(res.error);
  }
  loading.value = false;
}

async function loadSettings() {
  settingsLoading.value = true;
  const res = await fetchFeedbackSettings();
  if (res.success && res.data) {
    settings.value = res.data;
  }
  settingsLoading.value = false;
}

async function toggleReceive(enabled: boolean) {
  savingReceive.value = true;
  const res = await updateFeedbackSettings({
    ...settings.value,
    receive_enabled: enabled,
  });
  savingReceive.value = false;
  if (res.success && res.data) {
    settings.value = res.data;
    toast.success(enabled ? "Accepting new feedback" : "Dropping new feedback");
  } else {
    toast.error(res.error || "Failed to update");
  }
}

async function toggleSend(enabled: boolean) {
  savingSend.value = true;
  const res = await updateFeedbackSettings({
    ...settings.value,
    send_to_main_enabled: enabled,
  });
  savingSend.value = false;
  if (res.success && res.data) {
    settings.value = res.data;
    toast.success(
      enabled
        ? "Users on this instance can now send feedback to bureaucat.org"
        : "Feedback button hidden for users on this instance"
    );
  } else {
    toast.error(res.error || "Failed to update");
  }
}

async function toggleStoreLocally(enabled: boolean) {
  savingStore.value = true;
  const res = await updateFeedbackSettings({
    ...settings.value,
    store_sent_locally: enabled,
  });
  savingStore.value = false;
  if (res.success && res.data) {
    settings.value = res.data;
    toast.success(
      enabled
        ? "Local copies of outbound feedback will be saved"
        : "Outbound feedback will no longer be mirrored locally"
    );
  } else {
    toast.error(res.error || "Failed to update");
  }
}

async function handleDelete(item: FeedbackItem) {
  if (!confirm("Delete this feedback entry? This cannot be undone.")) return;
  const res = await remove(item.id);
  if (res.success) {
    items.value = items.value.filter((i) => i.id !== item.id);
    total.value = Math.max(0, total.value - 1);
    toast.success("Deleted");
  } else {
    toast.error(res.error || "Failed to delete");
  }
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleString();
}

function goToPage(p: number) {
  if (p < 1 || p > totalPages.value) return;
  loadList(p);
}

onMounted(() => {
  loadSettings();
  loadList(1);
});
</script>

<template>
  <AdminPage title="Feedback" description="Anonymous messages received by this instance.">
    <div class="space-y-4">
      <AdminSection title="Accept incoming feedback">
        <template #description>
          When off, submissions to this instance's <span class="font-mono">/api/v1/feedback</span> are rejected
          with 503. Incoming POSTs are rate-limited to 5 per IP per hour regardless of this setting.
        </template>
        <template #action>
          <Switch
            aria-label="Accept incoming feedback"
            :checked="settings.receive_enabled"
            :disabled="settingsLoading || savingReceive"
            @update:checked="toggleReceive"
          />
        </template>
      </AdminSection>

      <AdminSection title="Store a local copy of outbound feedback">
        <template #description>
          On by default. When users here send feedback to bureaucat.org, a copy is also saved to this
          instance, tagged with a <span class="font-mono">local:</span> origin so you can tell them apart below.
        </template>
        <template #action>
          <Switch
            aria-label="Store a local copy of outbound feedback"
            :checked="settings.store_sent_locally"
            :disabled="settingsLoading || savingStore"
            @update:checked="toggleStoreLocally"
          />
        </template>
      </AdminSection>

      <AdminSection
        title="Let users send feedback to bureaucat.org"
        description="Off by default. When on, a feedback button appears in the sidebar for every signed-in user. Submissions go straight to bureaucat.org and nothing is stored here."
      >
        <template #action>
          <Switch
            aria-label="Let users send feedback to bureaucat.org"
            :checked="settings.send_to_main_enabled"
            :disabled="settingsLoading || savingSend"
            @update:checked="toggleSend"
          />
        </template>
      </AdminSection>
    </div>

    <div class="mt-10 mb-3 flex items-baseline gap-2">
      <h2 class="text-base font-semibold">Received messages</h2>
      <span v-if="!loading" class="text-sm tabular-nums text-muted-foreground">{{ total }}</span>
    </div>

    <div v-if="loading" class="flex items-center justify-center rounded-lg border py-12">
      <Loader2 class="size-5 animate-spin text-muted-foreground" />
    </div>

    <div
      v-else-if="items.length === 0"
      class="flex flex-col items-center justify-center rounded-lg border border-dashed px-6 py-12"
    >
      <Inbox class="size-5 text-muted-foreground" />
      <p class="mt-3 text-sm font-medium">No feedback yet</p>
      <p class="mt-1 max-w-sm text-center text-xs text-muted-foreground">
        When anyone on any Bureaucat instance sends feedback to this server, it'll show up here.
      </p>
    </div>

    <div v-else class="overflow-hidden rounded-lg border bg-card">
      <ul class="divide-y">
        <li v-for="item in items" :key="item.id" class="group flex items-start justify-between gap-4 px-4 py-3">
          <div class="min-w-0 flex-1">
            <p class="whitespace-pre-wrap break-words text-sm">{{ item.message }}</p>
            <div class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
              <span>{{ formatDate(item.created_at) }}</span>
              <span v-if="item.source_origin" class="font-mono">{{ item.source_origin }}</span>
              <span
                v-if="item.user_agent"
                class="max-w-[24rem] truncate font-mono"
                :title="item.user_agent"
              >
                {{ item.user_agent }}
              </span>
            </div>
          </div>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="Delete feedback"
            class="text-muted-foreground hover:text-destructive"
            @click="handleDelete(item)"
          >
            <Trash2 class="size-4" />
          </Button>
        </li>
      </ul>

      <div
        v-if="totalPages > 1"
        class="flex items-center justify-between gap-2 border-t bg-muted/40 px-4 py-2"
      >
        <p class="text-xs tabular-nums text-muted-foreground">Page {{ page }} of {{ totalPages }}</p>
        <div class="flex items-center gap-2">
          <Button variant="outline" size="icon-sm" aria-label="Previous page" :disabled="page <= 1" @click="goToPage(page - 1)">
            <ChevronLeft class="size-4" />
          </Button>
          <Button variant="outline" size="icon-sm" aria-label="Next page" :disabled="page >= totalPages" @click="goToPage(page + 1)">
            <ChevronRight class="size-4" />
          </Button>
        </div>
      </div>
    </div>
  </AdminPage>
</template>
