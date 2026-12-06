<script setup lang="ts">
import { Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";

const MIN = 0.1;
const MAX = 0.9;

const { fetchSearchSettings, updateSearchSettings } = useSettings();

const threshold = ref(0.5);
const loaded = ref(false);
const saving = ref(false);

const valid = computed(() => Number.isFinite(threshold.value) && threshold.value >= MIN && threshold.value <= MAX);
const hint = computed(() => {
  if (!valid.value) return `Enter a value between ${MIN} and ${MAX}.`;
  if (threshold.value < 0.3) return "Very lenient: catches bad typos, but short words match loosely.";
  if (threshold.value < 0.5) return "Lenient: tolerates typos and partial words.";
  if (threshold.value < 0.7) return "Balanced: small typos only.";
  return "Strict: close to exact spelling.";
});

onMounted(async () => {
  const res = await fetchSearchSettings();
  if (res.success && res.data) threshold.value = res.data.typo_threshold;
  else toast.error(res.error || "Failed to load search settings");
  loaded.value = true;
});

async function handleSave() {
  if (!valid.value) return;
  saving.value = true;
  const res = await updateSearchSettings({ typo_threshold: Math.round(threshold.value * 100) / 100 });
  saving.value = false;
  if (res.success) toast.success("Search settings saved");
  else toast.error(res.error || "Failed to save search settings");
}
</script>

<template>
  <Card>
    <CardContent class="space-y-4 pt-6">
      <div class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div class="space-y-1.5">
          <Label for="typo-threshold">Typo tolerance threshold</Label>
          <p class="text-sm text-muted-foreground">
            How closely a word must resemble a task title or file name to count as a typo match.
            Lower is more forgiving. Default 0.5.
          </p>
        </div>
        <Input
          id="typo-threshold"
          v-model.number="threshold"
          type="number"
          :min="MIN"
          :max="MAX"
          step="0.05"
          class="w-full sm:w-28"
          :disabled="!loaded || saving"
          :aria-invalid="!valid"
        />
      </div>
      <p class="text-xs" :class="valid ? 'text-muted-foreground' : 'text-destructive'">{{ hint }}</p>
      <div class="flex justify-end">
        <Button :disabled="!loaded || saving || !valid" @click="handleSave">
          <Loader2 v-if="saving" class="mr-2 size-4 animate-spin" />
          Save Changes
        </Button>
      </div>
    </CardContent>
  </Card>
</template>
