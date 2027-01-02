<script setup lang="ts">
import { Loader2, Pencil, Plus, Trash2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { SharedField, Workspace } from "~/types";
import { fieldSummary } from "~/utils/templateFields";

const props = defineProps<{ workspace: Workspace }>();

const { listSharedFields, deleteSharedField } = useSharedFields();

const fields = ref<SharedField[]>([]);
const loading = ref(true);
const dialogOpen = ref(false);
const editing = ref<SharedField | null>(null);
const confirmDelete = ref<SharedField | null>(null);
const deleting = ref(false);

async function load() {
  loading.value = true;
  const result = await listSharedFields(props.workspace.workspace_key);
  loading.value = false;
  if (!result.success) {
    toast.error(result.error || "Failed to load shared fields");
    return;
  }
  fields.value = result.data ?? [];
}

function openDialog(f: SharedField | null) {
  editing.value = f;
  dialogOpen.value = true;
}

function upsert(saved: SharedField) {
  fields.value = [...fields.value.filter((f) => f.id !== saved.id), saved].sort((a, b) =>
    a.label.localeCompare(b.label)
  );
}

function usage(f: SharedField) {
  if (!f.template_count) return "not used yet";
  return `used in ${f.template_count} template${f.template_count === 1 ? "" : "s"}`;
}

async function doDelete() {
  const f = confirmDelete.value;
  if (!f) return;
  deleting.value = true;
  const result = await deleteSharedField(props.workspace.workspace_key, f.id);
  deleting.value = false;
  if (!result.success) {
    toast.error(result.error || "Failed to delete shared field");
    return;
  }
  fields.value = fields.value.filter((x) => x.id !== f.id);
  confirmDelete.value = null;
  toast.success("Shared field deleted");
}

watch(() => props.workspace.id, load, { immediate: true });
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div>
        <h3 class="font-semibold">Shared fields</h3>
        <p class="max-w-2xl text-sm text-muted-foreground">
          Define a field once, like Location, and use it in task templates of any project in this workspace. Changes
          here reach every template that uses it.
        </p>
      </div>
      <Button size="sm" @click="openDialog(null)">
        <Plus class="mr-1.5 size-4" />
        Add shared field
      </Button>
    </div>

    <div v-if="loading" class="flex items-center justify-center py-10">
      <Loader2 class="size-6 animate-spin text-muted-foreground" />
    </div>
    <p
      v-else-if="!fields.length"
      class="rounded-lg border border-dashed py-10 text-center text-sm text-muted-foreground"
    >
      No shared fields yet.
    </p>
    <ul v-else class="divide-y rounded-md border">
      <li v-for="f in fields" :key="f.id" class="flex items-center gap-1 px-3 py-2">
        <div class="min-w-0 flex-1">
          <p class="truncate text-sm font-medium">{{ f.label }}</p>
          <p class="truncate text-xs text-muted-foreground">{{ fieldSummary(f) }} · {{ usage(f) }}</p>
        </div>
        <Button
          variant="ghost"
          size="icon-sm"
          class="text-muted-foreground"
          :aria-label="`Edit ${f.label}`"
          @click="openDialog(f)"
        >
          <Pencil class="size-3.5" />
        </Button>
        <Button
          variant="ghost"
          size="icon-sm"
          class="text-destructive hover:text-destructive"
          :aria-label="`Delete ${f.label}`"
          @click="confirmDelete = f"
        >
          <Trash2 class="size-3.5" />
        </Button>
      </li>
    </ul>

    <SharedFieldDialog v-model:open="dialogOpen" :workspace="workspace" :field="editing" @saved="upsert" />

    <Dialog :open="!!confirmDelete" @update:open="(v: boolean) => { if (!v) confirmDelete = null; }">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Delete shared field?</DialogTitle>
          <DialogDescription>
            Templates using "{{ confirmDelete?.label }}" keep it as a normal field, but it no longer updates from here.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" :disabled="deleting" @click="confirmDelete = null">Cancel</Button>
          <Button variant="destructive" :disabled="deleting" @click="doDelete">
            <Loader2 v-if="deleting" class="mr-2 size-4 animate-spin" />
            Delete
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
