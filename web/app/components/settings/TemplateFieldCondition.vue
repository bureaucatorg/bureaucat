<script setup lang="ts">
import { ChevronDown, GitBranch, X } from "lucide-vue-next";
import type { EditableTemplateField, ProjectMember } from "~/types";
import { choicesOf, CONDITION_OPS, conditionProblem, opNeedsValue } from "~/utils/templateConditions";

const props = defineProps<{
  fields: EditableTemplateField[];
  index: number;
  members: ProjectMember[];
  disabled?: boolean;
}>();

const condition = defineModel<EditableTemplateField["showIf"]>({ required: true });

const earlier = computed(() => props.fields.slice(0, props.index));
const source = computed(() => props.fields.find((f) => f.uid === condition.value?.field));
const ops = computed(() => (source.value ? CONDITION_OPS[source.value.type] : []));
const opLabel = computed(() => ops.value.find((o) => o.value === condition.value?.op)?.label);
const options = computed(() => (source.value ? choicesOf(source.value) : []));
const picked = computed(() => options.value.filter((o) => condition.value?.values.includes(o)));
const problem = computed(() => conditionProblem(props.fields, props.index));

function nameOf(f: EditableTemplateField) {
  return f.label.trim() || `Field ${props.fields.indexOf(f) + 1}`;
}

function pickSource(f: EditableTemplateField) {
  condition.value = { field: f.uid, op: CONDITION_OPS[f.type][0]!.value, values: [], value: "" };
}

function patch(change: Partial<NonNullable<EditableTemplateField["showIf"]>>) {
  if (condition.value) condition.value = { ...condition.value, ...change };
}
</script>

<template>
  <div v-if="condition" class="space-y-1.5 border-t pt-3">
    <div class="flex items-start gap-2">
      <div class="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
        <span class="shrink-0 text-xs text-muted-foreground">Show when</span>
        <SearchableSelect
          :items="earlier"
          :get-search-text="nameOf"
          :get-key="(f) => f.uid"
          placeholder="Search fields..."
          empty-text="No fields above this one"
          @select="pickSource"
        >
          <template #trigger>
            <Button
              type="button"
              variant="outline"
              size="sm"
              class="max-w-full justify-between font-normal sm:max-w-48"
              aria-label="Field this depends on"
              :disabled="disabled"
            >
              <span class="truncate">{{ source ? nameOf(source) : "Pick a field" }}</span>
              <ChevronDown class="size-3.5 opacity-50" />
            </Button>
          </template>
          <template #option="{ item }">
            <span class="truncate">{{ nameOf(item) }}</span>
          </template>
        </SearchableSelect>

        <SearchableSelect
          v-if="source"
          :items="ops"
          :get-search-text="(o) => o.label"
          :get-key="(o) => o.value"
          placeholder="Search conditions..."
          content-class="w-48"
          @select="(o) => patch({ op: o.value })"
        >
          <template #trigger>
            <Button
              type="button"
              variant="outline"
              size="sm"
              class="justify-between font-normal"
              aria-label="Condition"
              :disabled="disabled"
            >
              {{ opLabel ?? "Pick a condition" }}
              <ChevronDown class="size-3.5 opacity-50" />
            </Button>
          </template>
          <template #option="{ item }">{{ item.label }}</template>
        </SearchableSelect>

        <template v-if="source && opLabel && opNeedsValue(condition.op)">
          <div v-if="source.type === 'select'" class="min-w-0 sm:min-w-48 sm:flex-1">
            <TokenSelect
              :selected="picked"
              :available="options.filter((o) => !picked.includes(o))"
              :get-key="(o: string) => o"
              :get-search-text="(o: string) => o"
              :disabled="disabled"
              placeholder="Pick options..."
              empty-text="No options left"
              @add="(o: string) => patch({ values: [...picked, o] })"
              @remove="(o: string) => patch({ values: picked.filter((v) => v !== o) })"
            >
              <template #chip="{ item }">
                <span class="truncate">{{ item }}</span>
              </template>
              <template #option="{ item }">{{ item }}</template>
            </TokenSelect>
          </div>
          <div v-else-if="source.type === 'user'" class="min-w-0 sm:min-w-48 sm:flex-1">
            <MemberTokenSelect
              :model-value="picked"
              :members="members.filter((m) => options.includes(m.user_id))"
              :disabled="disabled"
              placeholder="Pick users..."
              @update:model-value="(ids) => patch({ values: ids })"
            />
          </div>
          <Input
            v-else
            :model-value="condition.value"
            :type="source.type === 'number' ? 'number' : 'text'"
            :step="source.type === 'number' ? 'any' : undefined"
            placeholder="Value"
            aria-label="Value to compare with"
            class="h-8 sm:w-40 sm:flex-1"
            :disabled="disabled"
            @update:model-value="(v) => patch({ value: String(v) })"
          />
        </template>
      </div>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        class="shrink-0 text-muted-foreground"
        aria-label="Remove condition"
        title="Always show this field"
        :disabled="disabled"
        @click="condition = null"
      >
        <X class="size-3.5" />
      </Button>
    </div>
    <p v-if="problem" class="text-xs" :class="problem.broken ? 'text-destructive' : 'text-muted-foreground'">
      {{ problem.text }}
    </p>
  </div>
  <Button
    v-else-if="earlier.length"
    type="button"
    variant="ghost"
    size="sm"
    class="-ml-2.5 text-muted-foreground"
    :disabled="disabled"
    @click="pickSource(earlier[earlier.length - 1]!)"
  >
    <GitBranch class="size-3.5" />
    Add condition
  </Button>
</template>
