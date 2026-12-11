<script setup lang="ts">
import { ToggleGroup, ToggleGroupItem } from "~/components/ui/toggle-group";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "~/components/ui/tooltip";
import type { SplitRankItem, SplitRankSort, TrendSeries } from "~/utils/stats";

const props = defineProps<{
  title: string;
  items: SplitRankItem[];
  series: TrendSeries[];
  sorts: SplitRankSort[];
  limit: number;
}>();

const sortBy = ref(props.sorts[0]?.value ?? "");
const hidden = ref(new Set<string>());

const sum = (item: SplitRankItem, keys: string[]) => keys.reduce((acc, k) => acc + (item.values[k] ?? 0), 0);
const total = (item: SplitRankItem) => sum(item, props.series.map((s) => s.key));

const activeSort = computed(() => props.sorts.find((s) => s.value === sortBy.value));

const ranked = computed(() => {
  const keys = activeSort.value?.keys ?? [];
  return props.items
    .filter((item) => sum(item, keys) > 0)
    .sort((a, b) => sum(b, keys) - sum(a, keys) || total(b) - total(a) || a.key.localeCompare(b.key))
    .slice(0, props.limit);
});

const orderedSeries = computed(() => {
  const keys = activeSort.value?.keys ?? [];
  return [...props.series.filter((s) => keys.includes(s.key)), ...props.series.filter((s) => !keys.includes(s.key))];
});

const visibleSeries = computed(() => orderedSeries.value.filter((s) => !hidden.value.has(s.key)));
const visibleTotal = (item: SplitRankItem) => sum(item, visibleSeries.value.map((s) => s.key));

const max = computed(() => Math.max(1, ...ranked.value.map(visibleTotal)));

function toggleSeries(key: string) {
  const next = new Set(hidden.value);
  if (next.has(key)) next.delete(key);
  else if (next.size < props.series.length - 1) next.add(key);
  hidden.value = next;
}

const pointer: { x: number; bar: HTMLElement | null } = { x: 0, bar: null };

const cursorAnchor = {
  getBoundingClientRect() {
    const r = pointer.bar?.getBoundingClientRect();
    return new DOMRect(pointer.x, r?.top ?? 0, 0, r?.height ?? 0);
  },
};

function trackPointer(e: PointerEvent) {
  pointer.x = e.clientX;
  pointer.bar = (e.currentTarget as HTMLElement).querySelector("[data-bar]");
}

function setSort(v: unknown) {
  if (typeof v !== "string" || !v) return;
  sortBy.value = v;
  hidden.value = new Set();
}
</script>

<template>
  <div class="flex flex-col overflow-hidden rounded-lg border bg-card text-card-foreground">
    <div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 px-4 pt-3 pb-2">
      <p class="text-xs font-medium text-muted-foreground">{{ title }}</p>
      <ToggleGroup type="single" variant="outline" size="sm" :model-value="sortBy" @update:model-value="setSort">
        <ToggleGroupItem v-for="s in sorts" :key="s.value" :value="s.value" class="h-7 px-2.5 text-xs">
          {{ s.label }}
        </ToggleGroupItem>
      </ToggleGroup>
    </div>
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 pb-2.5 text-xs text-muted-foreground">
      <button
        v-for="s in orderedSeries"
        :key="s.key"
        type="button"
        class="flex items-center gap-1.5 rounded-sm transition-opacity hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        :class="{ 'opacity-40 line-through': hidden.has(s.key) }"
        :aria-pressed="!hidden.has(s.key)"
        :title="hidden.has(s.key) ? `Show ${s.label}` : `Hide ${s.label}`"
        @click="toggleSeries(s.key)"
      >
        <span class="size-2 rounded-[2px]" :style="{ backgroundColor: s.color }" />
        {{ s.label }}
      </button>
    </div>
    <p v-if="!ranked.length" class="flex h-48 items-center justify-center border-t text-sm text-muted-foreground">
      {{ activeSort?.emptyText }}
    </p>
    <TooltipProvider v-else :delay-duration="150">
      <ol class="divide-y border-t">
        <li v-for="item in ranked" :key="item.key">
          <Tooltip>
            <TooltipTrigger as-child :reference="cursorAnchor">
              <div class="cursor-default px-4 py-2.5" @pointerenter="trackPointer" @pointermove="trackPointer">
                <p class="truncate text-sm">
                  <span>{{ item.label }}</span>
                  <span v-if="item.prefix" class="ml-2 font-mono text-xs text-muted-foreground">{{ item.prefix }}</span>
                </p>
                <div data-bar class="mt-1.5 h-1.5 w-full rounded-full bg-muted">
                  <div class="flex h-full overflow-hidden rounded-full" :style="{ width: `${(visibleTotal(item) / max) * 100}%` }">
                    <span
                      v-for="s in visibleSeries"
                      :key="s.key"
                      class="h-full"
                      :style="{ width: `${((item.values[s.key] ?? 0) / Math.max(1, visibleTotal(item))) * 100}%`, backgroundColor: s.color }"
                    />
                  </div>
                </div>
              </div>
            </TooltipTrigger>
            <TooltipContent side="top" update-position-strategy="always">
              <div class="grid min-w-32 gap-1">
                <div v-for="s in visibleSeries" :key="s.key" class="flex items-center gap-2">
                  <span class="size-2 rounded-[2px]" :style="{ backgroundColor: s.color }" />
                  <span class="flex-1">{{ s.label }}</span>
                  <span class="font-medium tabular-nums">{{ (item.values[s.key] ?? 0).toLocaleString() }}</span>
                </div>
              </div>
            </TooltipContent>
          </Tooltip>
        </li>
      </ol>
    </TooltipProvider>
  </div>
</template>
