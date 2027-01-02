<script setup lang="ts">
import { Link2, Plus, Unlink } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { EditableTemplateField, ProjectMember, SharedField } from "~/types";
import { dropFormerMembers } from "~/utils/templateConditions";
import { blankField, editableField, fieldDefinition, fieldSummary } from "~/utils/templateFields";

const props = defineProps<{ members: ProjectMember[]; disabled?: boolean }>();

const fields = defineModel<EditableTemplateField[]>({ required: true });

const { currentProject } = useProjects();
const { workspaces } = useWorkspaces();
const { listSharedFields } = useSharedFields();

const knownFields = computed(() => dropFormerMembers(fields.value, props.members));

const sharedFields = ref<SharedField[]>([]);
const workspaceKey = computed(
  () => workspaces.value.find((w) => w.id === currentProject.value?.workspace_id)?.workspace_key
);
const unusedSharedFields = computed(() => {
  const used = new Set(fields.value.map((f) => f.sharedFieldId));
  return sharedFields.value.filter((s) => !used.has(s.id));
});

watch(
  workspaceKey,
  async (key) => {
    sharedFields.value = [];
    if (!key) return;
    const result = await listSharedFields(key);
    if (key !== workspaceKey.value) return;
    if (result.success) sharedFields.value = result.data ?? [];
    else toast.error(result.error || "Failed to load shared fields");
  },
  { immediate: true }
);

let seq = 0;
const newUid = () => `new-${Date.now()}-${seq++}`;

function addField() {
  fields.value = [...fields.value, blankField(newUid())];
}

function addSharedField(s: SharedField) {
  fields.value = [...fields.value, { ...editableField(s, newUid()), sharedFieldId: s.id }];
}

function removeField(i: number) {
  fields.value = fields.value.filter((_, idx) => idx !== i);
}

function move(i: number, dir: -1 | 1) {
  const j = i + dir;
  if (j < 0 || j >= fields.value.length) return;
  const next = [...fields.value];
  [next[i], next[j]] = [next[j]!, next[i]!];
  fields.value = next;
}
</script>

<template>
  <div class="space-y-3">
    <div
      v-for="(f, i) in fields"
      :key="f.uid"
      class="space-y-3 rounded-md border p-3"
      :class="f.sharedFieldId && 'bg-muted/30'"
    >
      <div v-if="f.sharedFieldId" class="flex flex-col gap-2 sm:flex-row sm:items-center">
        <div class="min-w-0 flex-1">
          <div class="flex items-center gap-2">
            <span class="truncate text-sm font-medium">{{ f.label }}</span>
            <Badge variant="secondary" class="shrink-0 gap-1">
              <Link2 class="size-3" />
              Shared
            </Badge>
          </div>
          <p class="text-xs text-muted-foreground">{{ fieldSummary(fieldDefinition(f)) }}</p>
        </div>
        <div class="flex items-center gap-2">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            class="h-7 text-muted-foreground"
            title="Turn into a normal field that no longer follows the workspace"
            :disabled="disabled"
            @click="f.sharedFieldId = null"
          >
            <Unlink class="size-3.5" />
            Detach
          </Button>
          <TemplateFieldActions
            :first="i === 0"
            :last="i === fields.length - 1"
            :disabled="disabled"
            @move="(dir) => move(i, dir)"
            @remove="removeField(i)"
          />
        </div>
      </div>

      <TemplateFieldInputs v-else :model-value="f" :members="members" :disabled="disabled">
        <template #actions>
          <TemplateFieldActions
            :first="i === 0"
            :last="i === fields.length - 1"
            :disabled="disabled"
            @move="(dir) => move(i, dir)"
            @remove="removeField(i)"
          />
        </template>
      </TemplateFieldInputs>

      <TemplateFieldCondition v-model="f.showIf" :fields="knownFields" :index="i" :members="members" :disabled="disabled" />
    </div>

    <div class="flex flex-wrap gap-2">
      <Button type="button" variant="outline" size="sm" :disabled="disabled" @click="addField">
        <Plus class="mr-1.5 size-4" />
        Add field
      </Button>
      <SearchableSelect
        :items="unusedSharedFields"
        :get-search-text="(s) => s.label"
        :get-key="(s) => s.id"
        placeholder="Search shared fields..."
        :empty-text="
          sharedFields.length
            ? 'No shared fields left to add'
            : 'No shared fields yet. Workspace admins add them in the workspace settings.'
        "
        content-class="w-72 max-w-[calc(100vw-2rem)]"
        @select="addSharedField"
      >
        <template #trigger>
          <Button type="button" variant="outline" size="sm" :disabled="disabled">
            <Link2 class="mr-1.5 size-4" />
            Add shared field
          </Button>
        </template>
        <template #option="{ item }">
          <span class="min-w-0">
            <span class="block truncate">{{ item.label }}</span>
            <span class="block truncate text-xs text-muted-foreground">{{ fieldSummary(item) }}</span>
          </span>
        </template>
      </SearchableSelect>
    </div>
  </div>
</template>
