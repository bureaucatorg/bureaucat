<script setup lang="ts">
import { Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { WebhookSettings } from "~/types";

const { fetchWebhookSettings, updateWebhookSettings } = useWebhooks();

const allowHTTP = ref(false);
const cidrs = ref("");
const loaded = ref(false);
const saving = ref(false);

function apply(settings: WebhookSettings) {
  allowHTTP.value = settings.allow_http;
  cidrs.value = settings.allowed_internal_cidrs.join("\n");
}

onMounted(async () => {
  const res = await fetchWebhookSettings();
  if (!res.success || !res.data) {
    toast.error(res.error || "Failed to load webhook settings");
    return;
  }
  apply(res.data);
  loaded.value = true;
});

async function handleSave() {
  saving.value = true;
  const res = await updateWebhookSettings({
    allow_http: allowHTTP.value,
    allowed_internal_cidrs: cidrs.value.split(/[\s,]+/).filter(Boolean),
  });
  saving.value = false;
  if (!res.success || !res.data) {
    toast.error(res.error || "Failed to save webhook settings");
    return;
  }
  apply(res.data);
  toast.success("Webhook settings saved");
}
</script>

<template>
  <AdminSection
    title="Webhooks"
    description="Where workspace admins can send webhooks. Public https:// addresses always work."
  >
    <div class="space-y-4">
      <div class="space-y-2">
        <Label for="webhook-cidrs">Allowed internal networks</Label>
        <Textarea
          id="webhook-cidrs"
          v-model="cidrs"
          rows="3"
          class="font-mono text-sm"
          placeholder="10.20.0.0/16"
          :disabled="!loaded || saving"
        />
        <p class="text-xs text-muted-foreground">
          One CIDR or IP per line. Every other private, loopback or link-local address stays blocked.
        </p>
      </div>
      <div class="flex items-center justify-between gap-4">
        <div class="space-y-0.5">
          <Label>Allow http://</Label>
          <p class="text-xs text-muted-foreground">Payloads stay signed, but anyone on the network path can read them.</p>
        </div>
        <Switch
          aria-label="Allow http:// webhooks"
          :checked="allowHTTP"
          :disabled="!loaded || saving"
          @update:checked="allowHTTP = $event"
        />
      </div>
    </div>
    <template #hint>Applies to existing webhooks too.</template>
    <template #footer>
      <Button size="sm" :disabled="!loaded || saving" @click="handleSave">
        <Loader2 v-if="saving" class="size-3.5 animate-spin" />
        Save
      </Button>
    </template>
  </AdminSection>
</template>
