<script setup lang="ts">
import type { Component } from "vue";
import { Search, Loader2 } from "lucide-vue-next";
import type { SearchFilterOption } from "~/composables/useSearchFilterOptions";

const props = defineProps<{
  modelValue: string;
  type: "tasks" | "pages";
  selectedProjects: string[];
  loading?: boolean;
  autofocus?: boolean;
}>();

const emit = defineEmits<{
  "update:modelValue": [value: string];
  submit: [];
  /** True while the caret sits inside a filter being typed, so the page can hold off searching. */
  suggesting: [active: boolean];
}>();

interface Suggestion {
  key: string;
  label: string;
  hint?: string;
  icon?: Component;
  replacement: string;
  /** Keep suggesting after applying (a field name was completed, values come next). */
  chain: boolean;
}

const { optionsFor } = useSearchFilterOptions();
const inputEl = ref<HTMLInputElement | null>(null);
const suggestions = ref<Suggestion[]>([]);
const highlighted = ref(0);
const focused = ref(false);
const dismissed = ref(false);
const mode = ref<"field" | "value">("field");
const navigated = ref(false);
let span = { start: 0, end: 0 };
let requestId = 0;

const open = computed(() => focused.value && !dismissed.value && suggestions.value.length > 0);
const inFilter = ref(false);
watch([focused, inFilter], () => emit("suggesting", focused.value && inFilter.value));

function tokenSpan(value: string, caret: number) {
  let start = caret;
  const before = value.slice(0, caret);
  if ((before.match(/"/g)?.length ?? 0) % 2 === 1) start = before.lastIndexOf('"');
  while (start > 0 && !/\s/.test(value[start - 1]!)) start--;
  let end = caret;
  while (end < value.length && !/\s/.test(value[end]!)) end++;
  return { start, end };
}

function quoteIfNeeded(v: string) {
  return /\s/.test(v) ? `"${v.replace(/"/g, "")}"` : v;
}

async function refresh() {
  const el = inputEl.value;
  if (!el) return;
  const value = props.modelValue;
  const caret = el.selectionStart ?? value.length;
  span = tokenSpan(value, caret);
  const prefix = value.slice(span.start, caret);
  const neg = prefix.startsWith("-") ? "-" : "";
  const body = neg ? prefix.slice(1) : prefix;
  const id = ++requestId;
  const allowed = new Set(searchFilterFields(props.type).map((f) => f.name));

  const m = /^([A-Za-z]+)(:|(?=[<>]))(.*)$/.exec(body);
  inFilter.value = false;
  const field = m ? findSearchFilterField(m[1]!) : undefined;
  if (m && field && allowed.has(field.name) && (m[2] === ":" || field.kind === "date")) {
    let rest = m[3]!;
    let cmp = "";
    if (field.kind === "date") {
      cmp = /^[<>]=?/.exec(rest)?.[0] ?? "";
      rest = rest.slice(cmp.length);
    }
    rest = rest.replace(/^"/, "");
    inFilter.value = true;
    const comma = rest.lastIndexOf(",");
    const previous = comma >= 0 ? rest.slice(0, comma).split(",").filter(Boolean) : [];
    const partial = rest.slice(comma + 1);
    const options = await optionsFor(field, props.selectedProjects);
    if (id !== requestId) return;
    const lead = `${neg}${field.name}:`;
    mode.value = "value";
    suggestions.value = options
      .filter((o: SearchFilterOption) => !previous.includes(o.id) && (!partial || optionMatches(o, partial)))
      .slice(0, 8)
      .map((o: SearchFilterOption) => ({
        key: o.id,
        label: o.label,
        hint: o.hint ?? (o.label.toLowerCase() === o.id ? undefined : o.id),
        replacement: lead + quoteIfNeeded(cmp + [...previous, o.id].join(",")) + " ",
        chain: false,
      }));
  } else if (/^[A-Za-z]+$/.test(body)) {
    const q = body.toLowerCase();
    mode.value = "field";
    suggestions.value = searchFilterFields(props.type)
      .filter((f) => f.name.startsWith(q) || f.label.toLowerCase().startsWith(q))
      .map((f) => ({ key: f.name, label: `${neg}${f.name}:`, hint: f.label, icon: f.icon, replacement: `${neg}${f.name}:`, chain: true }));
  } else {
    suggestions.value = [];
  }
  highlighted.value = 0;
  navigated.value = false;
}

function accept(s: Suggestion) {
  const value = props.modelValue;
  const after = value.slice(span.end).replace(/^\s+/, "");
  const next = value.slice(0, span.start) + s.replacement + after;
  const caret = span.start + s.replacement.length;
  emit("update:modelValue", next);
  if (!s.chain) {
    suggestions.value = [];
    emit("submit");
  }
  nextTick(() => {
    inputEl.value?.setSelectionRange(caret, caret);
    refresh();
  });
}

function onInput(e: Event) {
  dismissed.value = false;
  emit("update:modelValue", (e.target as HTMLInputElement).value);
  nextTick(refresh);
}

function onKeydown(e: KeyboardEvent) {
  if (open.value) {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const n = suggestions.value.length;
      highlighted.value = (highlighted.value + (e.key === "ArrowDown" ? 1 : n - 1)) % n;
      navigated.value = true;
      return;
    }
    // Plain words can look like a field prefix ("is", "label"), so Enter only completes a field after arrowing to it.
    if (e.key === "Tab" || (e.key === "Enter" && (mode.value === "value" || navigated.value))) {
      const s = suggestions.value[highlighted.value];
      if (s) {
        e.preventDefault();
        accept(s);
        return;
      }
    }
    if (e.key === "Escape") {
      e.preventDefault();
      dismissed.value = true;
      return;
    }
  }
  if (e.key === "Enter") {
    e.preventDefault();
    emit("submit");
  }
}

function onBlur() {
  focused.value = false;
}

function onFocus() {
  focused.value = true;
  nextTick(refresh);
}

onMounted(() => {
  if (props.autofocus) inputEl.value?.focus();
});
</script>

<template>
  <div class="relative">
    <Search class="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
    <input
      ref="inputEl"
      :value="modelValue"
      type="search"
      role="combobox"
      aria-autocomplete="list"
      :aria-expanded="open"
      placeholder='Search tasks, comments and pages… type a filter like "assignee:" or "label:"'
      autocomplete="off"
      spellcheck="false"
      class="h-11 w-full min-w-0 rounded-md border border-input bg-transparent pl-9 pr-9 text-[15px] shadow-xs outline-none transition-[color,box-shadow] placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 dark:bg-input/30"
      @input="onInput"
      @keydown="onKeydown"
      @click="refresh"
      @keyup.left="refresh"
      @keyup.right="refresh"
      @keyup.home="refresh"
      @keyup.end="refresh"
      @focus="onFocus"
      @blur="onBlur"
    />
    <Loader2 v-if="loading" class="absolute right-3 top-1/2 size-4 -translate-y-1/2 animate-spin text-muted-foreground" />

    <div
      v-if="open"
      role="listbox"
      class="absolute left-0 right-0 top-full z-50 mt-1 max-h-72 overflow-y-auto rounded-md border bg-popover p-1 text-popover-foreground shadow-md sm:right-auto sm:min-w-80"
    >
      <button
        v-for="(s, i) in suggestions"
        :key="s.key"
        type="button"
        role="option"
        :aria-selected="i === highlighted"
        class="flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm"
        :class="i === highlighted ? 'bg-accent' : 'hover:bg-accent'"
        @mousedown.prevent="accept(s)"
        @mouseenter="highlighted = i"
      >
        <component :is="s.icon" v-if="s.icon" class="size-3.5 shrink-0 text-muted-foreground" />
        <span class="truncate" :class="{ 'font-mono text-xs': s.chain }">{{ s.label }}</span>
        <span v-if="s.hint" class="ml-auto truncate pl-3 text-xs text-muted-foreground">{{ s.hint }}</span>
      </button>
    </div>
  </div>
</template>
