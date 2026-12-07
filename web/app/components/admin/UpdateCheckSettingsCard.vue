<script setup lang="ts">
import { Newspaper } from "lucide-vue-next";
import { toast } from "vue-sonner";

const { fetchUpdateCheckSettings, updateUpdateCheckSettings } = useSettings();
const { load: loadReleases } = useReleases();

const enabled = ref(true);
const loaded = ref(false);
const saving = ref(false);

onMounted(async () => {
  const res = await fetchUpdateCheckSettings();
  if (res.success && res.data) enabled.value = res.data.enabled;
  else toast.error(res.error || "Failed to load update settings");
  loaded.value = true;
});

async function handleToggle(value: boolean) {
  const previous = enabled.value;
  enabled.value = value;
  saving.value = true;
  const res = await updateUpdateCheckSettings({ enabled: value });
  saving.value = false;
  if (!res.success) {
    enabled.value = previous;
    toast.error(res.error || "Failed to update settings");
    return;
  }
  toast.success(value ? "Update checks enabled" : "Update checks disabled");
  loadReleases();
}
</script>

<template>
  <Card>
    <CardContent class="pt-6">
      <div class="flex items-center justify-between gap-4">
        <div class="flex items-center gap-3">
          <Newspaper class="size-5 shrink-0 text-muted-foreground" />
          <div>
            <Label for="update-check" class="cursor-pointer font-medium">Check for updates</Label>
            <p class="text-sm text-muted-foreground">
              Check for new versions and show release notes under What's new
            </p>
          </div>
        </div>
        <Switch
          id="update-check"
          :checked="enabled"
          :disabled="!loaded || saving"
          @update:checked="handleToggle"
        />
      </div>
    </CardContent>
  </Card>
</template>
