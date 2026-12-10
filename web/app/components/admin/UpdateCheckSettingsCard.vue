<script setup lang="ts">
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
  <AdminSection
    title="Check for updates"
    description="Check for new versions and show release notes under What's new."
  >
    <template #action>
      <Switch
        id="update-check"
        aria-label="Check for updates"
        :checked="enabled"
        :disabled="!loaded || saving"
        @update:checked="handleToggle"
      />
    </template>
  </AdminSection>
</template>
