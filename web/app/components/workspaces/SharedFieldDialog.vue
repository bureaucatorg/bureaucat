<script setup lang="ts">
import { Loader2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { SharedField, Workspace, WorkspaceMember } from "~/types";
import { choicesOf, dropFormerMembers, hasChoices } from "~/utils/templateConditions";
import { blankField, editableField, fieldDefinition } from "~/utils/templateFields";

const props = defineProps<{ workspace: Workspace; field: SharedField | null }>();
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ saved: [field: SharedField] }>();

const { saveSharedField } = useSharedFields();
const { fetchAllMembers } = useWorkspaces();

const form = ref(blankField("shared"));
const members = ref<WorkspaceMember[] | null>(null);
const saving = ref(false);
const error = ref("");

const known = computed(() => dropFormerMembers([form.value], members.value ?? [])[0]!);
const canSave = computed(
  () =>
    !!known.value.label.trim() &&
    (!hasChoices(known.value.type) || choicesOf(known.value).length > 0) &&
    (known.value.type !== "user" || members.value !== null)
);

watch(open, async (isOpen) => {
  if (!isOpen) return;
  form.value = props.field ? editableField(props.field, "shared") : blankField("shared");
  error.value = "";
  members.value = null;
  const result = await fetchAllMembers(props.workspace.workspace_key);
  if (result.success) members.value = result.data ?? [];
  else toast.error(result.error || "Failed to load members");
});

async function save() {
  if (!canSave.value || saving.value) return;
  saving.value = true;
  error.value = "";
  const result = await saveSharedField(
    props.workspace.workspace_key,
    props.field?.id ?? null,
    fieldDefinition(known.value)
  );
  saving.value = false;
  if (!result.success || !result.data) {
    error.value = result.error || "Failed to save shared field";
    return;
  }
  toast.success("Shared field saved");
  emit("saved", result.data);
  open.value = false;
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>{{ field ? "Edit shared field" : "Add shared field" }}</DialogTitle>
        <DialogDescription>
          <template v-if="field?.template_count">
            Changes apply to {{ field.template_count }} template{{ field.template_count === 1 ? "" : "s" }} right away.
            Existing tasks stay as they are.
          </template>
          <template v-else>Templates in any project of this workspace can use it.</template>
        </DialogDescription>
      </DialogHeader>
      <form class="space-y-4" @submit.prevent="save">
        <TemplateFieldInputs :model-value="form" :members="members ?? []" :disabled="saving" />
        <p v-if="form.type === 'user'" class="text-xs text-muted-foreground">
          Each project only offers the people on this list who are its members.
        </p>
        <p v-if="error" class="break-words text-sm text-destructive" role="alert">{{ error }}</p>
        <DialogFooter>
          <Button type="button" variant="outline" :disabled="saving" @click="open = false">Cancel</Button>
          <Button type="submit" :disabled="saving || !canSave">
            <Loader2 v-if="saving" class="mr-2 size-4 animate-spin" />
            Save
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
