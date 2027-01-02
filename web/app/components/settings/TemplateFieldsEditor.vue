<script setup lang="ts">
import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-vue-next";
import type { EditableTemplateField, ProjectMember, TemplateFieldType } from "~/types";
import { dropFormerMembers, hasChoices } from "~/utils/templateConditions";

const props = defineProps<{ members: ProjectMember[]; disabled?: boolean }>();

const fields = defineModel<EditableTemplateField[]>({ required: true });

const knownFields = computed(() => dropFormerMembers(fields.value, props.members));

const fieldTypes: { value: TemplateFieldType; label: string }[] = [
  { value: "text", label: "Short text" },
  { value: "textarea", label: "Long text" },
  { value: "number", label: "Number" },
  { value: "select", label: "Select" },
  { value: "user", label: "Users" },
];

let seq = 0;

function addField() {
  fields.value = [
    ...fields.value,
    {
      uid: `new-${Date.now()}-${seq++}`,
      key: "",
      label: "",
      type: "text",
      description: "",
      required: true,
      optionsText: "",
      users: [],
      multiple: false,
      min: "",
      max: "",
      showIf: null,
    },
  ];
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
    >
      <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
        <Input
          v-model="f.label"
          placeholder="Field label, e.g. RAM (GB)"
          class="h-8 flex-1"
          :disabled="disabled"
        />
        <div class="flex items-center gap-2">
          <Select v-model="f.type" :disabled="disabled">
            <SelectTrigger class="h-8 w-32">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem v-for="t in fieldTypes" :key="t.value" :value="t.value">
                {{ t.label }}
              </SelectItem>
            </SelectContent>
          </Select>
          <label class="flex items-center gap-1.5 text-xs text-muted-foreground">
            <Switch v-model:checked="f.required" :disabled="disabled" />
            Required
          </label>
          <div class="ml-auto flex items-center sm:ml-0">
            <Button
              type="button"
              variant="ghost"
              size="icon"
              class="size-7"
              aria-label="Move up"
              :disabled="disabled || i === 0"
              @click="move(i, -1)"
            >
              <ArrowUp class="size-3.5" />
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              class="size-7"
              aria-label="Move down"
              :disabled="disabled || i === fields.length - 1"
              @click="move(i, 1)"
            >
              <ArrowDown class="size-3.5" />
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              class="size-7 text-destructive hover:text-destructive"
              aria-label="Remove field"
              :disabled="disabled"
              @click="removeField(i)"
            >
              <Trash2 class="size-3.5" />
            </Button>
          </div>
        </div>
      </div>

      <Input
        v-model="f.description"
        placeholder="Help text (optional)"
        class="h-8"
        :disabled="disabled"
      />

      <div v-if="hasChoices(f.type)" class="space-y-2">
        <div v-if="f.type === 'user'" class="space-y-1.5">
          <p class="text-xs text-muted-foreground">
            People can only pick from these users. Whoever is picked gets mentioned on the task.
          </p>
          <MemberTokenSelect
            v-model="f.users"
            :members="members"
            :disabled="disabled"
            placeholder="Add users to choose from..."
          />
        </div>
        <Textarea
          v-else
          v-model="f.optionsText"
          placeholder="One option per line"
          rows="3"
          :disabled="disabled"
        />
        <label class="flex items-center gap-2 text-xs text-muted-foreground">
          <Checkbox v-model="f.multiple" :disabled="disabled" />
          Allow multiple
        </label>
      </div>

      <div v-if="f.type === 'number'" class="grid grid-cols-2 gap-2">
        <Input
          v-model="f.min"
          type="number"
          placeholder="Min (optional)"
          class="h-8"
          :disabled="disabled"
        />
        <Input
          v-model="f.max"
          type="number"
          placeholder="Max (optional)"
          class="h-8"
          :disabled="disabled"
        />
      </div>

      <TemplateFieldCondition v-model="f.showIf" :fields="knownFields" :index="i" :members="members" :disabled="disabled" />
    </div>

    <Button type="button" variant="outline" size="sm" :disabled="disabled" @click="addField">
      <Plus class="mr-1.5 size-4" />
      Add field
    </Button>
  </div>
</template>
