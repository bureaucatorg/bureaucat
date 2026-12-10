<script setup lang="ts">
import { Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";

const MAX_DAYS = 3650;

const { fetchPATSettings, updatePATSettings } = useSettings();

const limited = ref(false);
const days = ref(90);
const savedDays = ref<number | null>(null);
const loaded = ref(false);
const saving = ref(false);

const valid = computed(() => !limited.value || (Number.isInteger(days.value) && days.value >= 1 && days.value <= MAX_DAYS));
const tightening = computed(() => limited.value && valid.value && (savedDays.value === null || days.value < savedDays.value));

onMounted(async () => {
  const res = await fetchPATSettings();
  if (res.success && res.data) {
    savedDays.value = res.data.max_lifetime_days;
    limited.value = res.data.max_lifetime_days !== null;
    if (res.data.max_lifetime_days !== null) days.value = res.data.max_lifetime_days;
  } else {
    toast.error(res.error || "Failed to load token settings");
  }
  loaded.value = true;
});

async function handleSave() {
  if (!valid.value) return;
  saving.value = true;
  const res = await updatePATSettings({ max_lifetime_days: limited.value ? days.value : null });
  saving.value = false;
  if (!res.success || !res.data) {
    toast.error(res.error || "Failed to save token settings");
    return;
  }
  savedDays.value = res.data.max_lifetime_days;
  const shortened = res.data.tokens_shortened ?? 0;
  toast.success(shortened > 0 ? `Token settings saved. ${shortened} existing token(s) now expire sooner.` : "Token settings saved");
}
</script>

<template>
  <AdminSection
    title="Personal access token lifetime"
    description="Cap how long tokens for the API, CLI and MCP may live. Off by default, so tokens may never expire."
  >
    <template #action>
      <Switch id="pat-limit" aria-label="Limit token lifetime" :checked="limited" :disabled="!loaded || saving" @update:checked="(v: boolean) => (limited = v)" />
    </template>
    <div v-if="limited" class="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
      <Label for="pat-max-days" class="text-xs font-medium text-muted-foreground">Maximum lifetime (days)</Label>
      <Input
        id="pat-max-days"
        v-model.number="days"
        type="number"
        min="1"
        :max="MAX_DAYS"
        class="h-8 w-full sm:w-24"
        :disabled="!loaded || saving"
        :aria-invalid="!valid"
      />
    </div>
    <template #hint>
      <span v-if="!valid" class="text-destructive">Enter a whole number of days between 1 and {{ MAX_DAYS }}.</span>
      <span v-else-if="tightening" class="text-amber-600 dark:text-amber-400">
        Existing tokens expiring later than {{ days }} days from now, or never, will be shortened to {{ days }} days.
      </span>
    </template>
    <template #footer>
      <Button size="sm" :disabled="!loaded || saving || !valid" @click="handleSave">
        <Loader2 v-if="saving" class="size-3.5 animate-spin" />
        Save
      </Button>
    </template>
  </AdminSection>
</template>
