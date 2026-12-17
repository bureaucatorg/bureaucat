<script setup lang="ts">
import { Loader2, TriangleAlert } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Webhook, WebhookProjectScope, Workspace } from "~/types";
import { WEBHOOK_EVENTS } from "~/types";

const props = defineProps<{
  workspace: Workspace;
  webhook?: Webhook | null;
}>();

const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ saved: [webhook: Webhook] }>();

const { createWebhook, updateWebhook } = useWebhooks();

const name = ref("");
const url = ref("");
const events = ref<string[]>([]);
const scope = ref<WebhookProjectScope>("all");
const projectIds = ref<string[]>([]);
const saving = ref(false);
const error = ref("");

const isEdit = computed(() => !!props.webhook);
const isPlainHTTP = computed(() => /^http:\/\//i.test(url.value.trim()));
const canSave = computed(
  () =>
    !!name.value.trim() &&
    !!url.value.trim() &&
    events.value.length > 0 &&
    (scope.value === "all" || projectIds.value.length > 0)
);

watch(open, (value) => {
  if (!value) return;
  error.value = "";
  name.value = props.webhook?.name ?? "";
  url.value = props.webhook?.url ?? "";
  events.value = props.webhook ? [...props.webhook.events] : WEBHOOK_EVENTS.map((e) => e.value);
  scope.value = props.webhook?.project_scope ?? "all";
  projectIds.value = [...(props.webhook?.project_ids ?? [])];
});

function toggleEvent(value: string) {
  events.value = events.value.includes(value) ? events.value.filter((e) => e !== value) : [...events.value, value];
}

async function submit() {
  if (!canSave.value) return;
  saving.value = true;
  error.value = "";
  const body = {
    name: name.value.trim(),
    url: url.value.trim(),
    events: events.value,
    project_scope: scope.value,
    project_ids: scope.value === "all" ? [] : projectIds.value,
  };
  const key = props.workspace.workspace_key;
  const result = props.webhook ? await updateWebhook(key, props.webhook.id, body) : await createWebhook(key, body);
  saving.value = false;
  if (!result.success || !result.data) {
    error.value = result.error || "Failed to save webhook";
    return;
  }
  if (isEdit.value) toast.success("Webhook updated");
  emit("saved", result.data);
  open.value = false;
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[90dvh] overflow-y-auto sm:max-w-lg">
      <DialogHeader>
        <DialogTitle>{{ isEdit ? "Edit webhook" : "New webhook" }}</DialogTitle>
        <DialogDescription>Bureaucat sends a signed POST request to this URL when the events below happen.</DialogDescription>
      </DialogHeader>

      <form class="space-y-5" @submit.prevent="submit">
        <div class="space-y-2">
          <Label for="webhook-name">Name</Label>
          <Input id="webhook-name" v-model="name" placeholder="e.g. Release bot" maxlength="100" required />
        </div>

        <div class="space-y-2">
          <Label for="webhook-url">URL</Label>
          <Input
            id="webhook-url"
            v-model="url"
            type="url"
            placeholder="https://example.com/webhooks/bureaucat"
            maxlength="2048"
            required
            :aria-invalid="!!error"
          />
          <p v-if="isPlainHTTP" class="flex items-start gap-1.5 text-xs text-muted-foreground">
            <TriangleAlert class="mt-0.5 size-3.5 shrink-0 text-amber-500" />
            Task contents travel unencrypted over http://. Anyone on the network path can read them.
          </p>
        </div>

        <div class="space-y-2">
          <Label>Events</Label>
          <div class="space-y-2">
            <div v-for="e in WEBHOOK_EVENTS" :key="e.value" class="flex items-start gap-2">
              <Checkbox
                :id="`webhook-event-${e.value}`"
                class="mt-0.5"
                :model-value="events.includes(e.value)"
                @update:model-value="toggleEvent(e.value)"
              />
              <Label :for="`webhook-event-${e.value}`" class="flex-col items-start gap-0.5 font-normal leading-5">
                {{ e.label }}
                <span v-if="e.hint" class="text-xs text-muted-foreground">{{ e.hint }}</span>
              </Label>
            </div>
          </div>
        </div>

        <ProjectScopePicker
          v-model:scope="scope"
          v-model:project-ids="projectIds"
          :workspace-id="workspace.id"
          id-prefix="webhook"
        />

        <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>

        <DialogFooter>
          <Button type="button" variant="outline" :disabled="saving" @click="open = false">Cancel</Button>
          <Button type="submit" :disabled="saving || !canSave">
            <Loader2 v-if="saving" class="mr-2 size-4 animate-spin" />
            {{ isEdit ? "Save" : "Create" }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
