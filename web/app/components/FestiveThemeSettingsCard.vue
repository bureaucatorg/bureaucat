<script setup lang="ts">
import { toast } from "vue-sonner";

const { festiveEnabled, festiveLoaded, fetchFestive, updateFestive } = useFestive();
const saving = ref(false);

onMounted(fetchFestive);

async function handleToggle(value: boolean) {
  saving.value = true;
  const res = await updateFestive(value);
  saving.value = false;
  if (!res.success) {
    toast.error(res.error || "Failed to update festive theme");
    return;
  }
  toast.success(value ? "Festive theme enabled" : "Festive theme disabled");
}
</script>

<template>
  <AdminSection
    title="Festive theme"
    description="Show seasonal decorations to everyone during festivals."
  >
    <template #action>
      <Switch
        id="festive-theme"
        aria-label="Festive theme"
        :checked="festiveEnabled"
        :disabled="!festiveLoaded || saving"
        @update:checked="handleToggle"
      />
    </template>
  </AdminSection>
</template>
