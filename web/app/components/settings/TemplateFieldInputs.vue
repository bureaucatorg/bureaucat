<script setup lang="ts">
import type { EditableTemplateField, MemberOption, TemplateFieldType } from "~/types";
import { hasChoices } from "~/utils/templateConditions";
import { FIELD_TYPE_LABELS } from "~/utils/templateFields";

defineProps<{ members: MemberOption[]; disabled?: boolean }>();

const field = defineModel<EditableTemplateField>({ required: true });

const fieldTypes = Object.entries(FIELD_TYPE_LABELS) as [TemplateFieldType, string][];
</script>

<template>
  <div class="space-y-3">
    <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
      <Input
        v-model="field.label"
        placeholder="Field label, e.g. RAM (GB)"
        aria-label="Field label"
        class="h-8 flex-1"
        :disabled="disabled"
      />
      <div class="flex items-center gap-2">
        <Select v-model="field.type" :disabled="disabled">
          <SelectTrigger class="h-8 w-32" aria-label="Field type">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem v-for="[value, label] in fieldTypes" :key="value" :value="value">
              {{ label }}
            </SelectItem>
          </SelectContent>
        </Select>
        <label class="flex items-center gap-1.5 text-xs text-muted-foreground">
          <Switch v-model:checked="field.required" :disabled="disabled" />
          Required
        </label>
        <slot name="actions" />
      </div>
    </div>

    <Input
      v-model="field.description"
      placeholder="Help text (optional)"
      class="h-8"
      :disabled="disabled"
    />

    <div v-if="hasChoices(field.type)" class="space-y-2">
      <div v-if="field.type === 'user'" class="space-y-1.5">
        <p class="text-xs text-muted-foreground">
          People can only pick from these users. Whoever is picked gets mentioned on the task.
        </p>
        <MemberTokenSelect
          v-model="field.users"
          :members="members"
          :disabled="disabled"
          placeholder="Add users to choose from..."
        />
      </div>
      <Textarea
        v-else
        v-model="field.optionsText"
        placeholder="One option per line"
        rows="3"
        :disabled="disabled"
      />
      <label class="flex items-center gap-2 text-xs text-muted-foreground">
        <Checkbox v-model="field.multiple" :disabled="disabled" />
        Allow multiple
      </label>
    </div>

    <div v-if="field.type === 'number'" class="grid grid-cols-2 gap-2">
      <Input
        v-model="field.min"
        type="number"
        placeholder="Min (optional)"
        class="h-8"
        :disabled="disabled"
      />
      <Input
        v-model="field.max"
        type="number"
        placeholder="Max (optional)"
        class="h-8"
        :disabled="disabled"
      />
    </div>
  </div>
</template>
