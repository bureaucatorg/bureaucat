<script setup lang="ts">
import { ChevronLeft, Check } from "lucide-vue-next";
import EntityMultiSelect from "~/components/shared/EntityMultiSelect.vue";
import type { SearchFilterField, SearchFilterOption } from "~/composables/useSearchFilterOptions";

const props = defineProps<{
  type: "tasks" | "pages";
  /** Project keys already in the query; their labels are offered for label:. */
  selectedProjects: string[];
}>();

const emit = defineEmits<{
  add: [token: string];
  cancel: [];
}>();

const { optionsFor } = useSearchFilterOptions();
const fields = computed(() => searchFilterFields(props.type));

type Step = "field" | "op" | "value";
const step = ref<Step>("field");
const field = ref<SearchFilterField | null>(null);
const negate = ref(false);
const dateCmp = ref<"" | ">" | "<">("");
const selected = ref<string[]>([]);
const freeText = ref("");
const customDate = ref("");
const valueOptions = ref<SearchFilterOption[]>([]);
const loadingOptions = ref(false);

const ops = computed(() => {
  if (field.value?.kind === "date") {
    return [
      { id: "on", label: "is within" },
      { id: "after", label: "is after" },
      { id: "before", label: "is before" },
    ];
  }
  return [
    { id: "is", label: "is" },
    { id: "not", label: "is not" },
  ];
});

const opLabel = computed(() => {
  if (field.value?.kind === "date") return dateCmp.value === ">" ? "is after" : dateCmp.value === "<" ? "is before" : "is within";
  return negate.value ? "is not" : "is";
});

async function chooseField(f: SearchFilterField) {
  field.value = f;
  selected.value = [];
  freeText.value = "";
  customDate.value = "";
  valueOptions.value = [];
  step.value = "op";
  loadingOptions.value = true;
  valueOptions.value = await optionsFor(f, props.selectedProjects);
  loadingOptions.value = false;
}

function chooseOp(id: string) {
  negate.value = id === "not";
  dateCmp.value = id === "after" ? ">" : id === "before" ? "<" : "";
  step.value = "value";
}

function back() {
  step.value = step.value === "value" ? "op" : "field";
}

const values = computed(() => {
  const f = field.value;
  if (!f) return [];
  if (f.kind === "date") return customDate.value ? [customDate.value] : selected.value.slice(-1);
  const typed = freeText.value
    .split(",")
    .map((v) => v.trim())
    .filter(Boolean);
  return [...new Set([...selected.value, ...typed])];
});

const canApply = computed(() => values.value.length > 0);
const preview = computed(() => {
  const f = field.value;
  if (!f || !canApply.value) return "";
  let value = values.value.join(",");
  if (f.kind === "date") value = dateCmp.value + value;
  if (/[\s"]/.test(value)) value = `"${value.replace(/"/g, "")}"`;
  return `${negate.value ? "-" : ""}${f.name}:${value}`;
});

function apply() {
  if (preview.value) emit("add", preview.value);
}
</script>

<template>
  <div class="w-72 overflow-hidden">
    <header class="flex items-center justify-between gap-2 border-b bg-muted/30 px-3 py-2">
      <button
        v-if="step !== 'field'"
        type="button"
        class="flex items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-foreground"
        @click="back"
      >
        <ChevronLeft class="size-3.5" />
        Back
      </button>
      <span class="ml-auto truncate text-xs font-medium text-muted-foreground">
        <template v-if="step === 'field'">Filter by&hellip;</template>
        <template v-else-if="field">
          {{ field.label }}
          <span v-if="step === 'value'" class="text-foreground">{{ opLabel }}</span>
        </template>
      </span>
    </header>

    <div v-if="step === 'field'" class="max-h-72 overflow-y-auto p-1.5">
      <button
        v-for="def in fields"
        :key="def.name"
        type="button"
        class="flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-sm transition-colors hover:bg-accent hover:text-accent-foreground"
        @click="chooseField(def)"
      >
        <div class="flex size-6 items-center justify-center rounded bg-muted/60">
          <component :is="def.icon" class="size-3.5 text-muted-foreground" />
        </div>
        {{ def.label }}
        <span class="ml-auto font-mono text-[10px] text-muted-foreground">{{ def.name }}:</span>
      </button>
    </div>

    <div v-else-if="step === 'op'" class="p-1.5">
      <button
        v-for="o in ops"
        :key="o.id"
        type="button"
        class="block w-full rounded-md px-2.5 py-2 text-left text-sm transition-colors hover:bg-accent hover:text-accent-foreground"
        @click="chooseOp(o.id)"
      >
        {{ o.label }}
      </button>
    </div>

    <div v-else-if="field">
      <p v-if="loadingOptions" class="px-3 py-2 text-xs text-muted-foreground">Loading&hellip;</p>
      <EntityMultiSelect
        v-else-if="valueOptions.length"
        :items="valueOptions as unknown as Record<string, unknown>[]"
        :model-value="selected"
        :multi="field.kind !== 'date'"
        :filter="(item, q) => optionMatches(item as unknown as SearchFilterOption, q)"
        placeholder="Find…"
        @update:model-value="(ids) => { selected = ids; if (field?.kind === 'date') customDate = ''; }"
      >
        <template #option="{ item }">
          <span class="truncate">{{ (item as unknown as SearchFilterOption).label }}</span>
          <span v-if="(item as unknown as SearchFilterOption).hint" class="ml-auto truncate font-mono text-[10px] text-muted-foreground">
            {{ (item as unknown as SearchFilterOption).hint }}
          </span>
        </template>
      </EntityMultiSelect>

      <div v-if="field.kind === 'date'" class="border-t p-2">
        <Label class="mb-1 block text-xs text-muted-foreground">Or a date</Label>
        <Input v-model="customDate" type="date" class="h-8 text-sm" @update:model-value="selected = []" />
      </div>
      <div v-else-if="field.freeText" class="border-t p-2">
        <Input
          v-model="freeText"
          :placeholder="field.kind === 'label' && !selectedProjects.length ? 'Label name (add a project to list labels)' : field.freeText"
          class="h-8 text-sm"
          @keydown.enter.prevent="apply"
        />
      </div>

      <div class="flex items-center justify-between gap-2 border-t px-3 py-2.5">
        <code class="min-w-0 truncate text-[11px] text-muted-foreground">{{ preview }}</code>
        <div class="flex shrink-0 items-center gap-2">
          <Button type="button" variant="ghost" size="sm" @click="emit('cancel')">Cancel</Button>
          <Button type="button" size="sm" :disabled="!canApply" @click="apply">
            <Check class="mr-1 size-3.5" />
            Apply
          </Button>
        </div>
      </div>
    </div>
  </div>
</template>
