<script setup lang="ts">
import { VisAxis, VisXYContainer, VisGroupedBar } from "@unovis/vue";
import {
  ChartContainer,
  ChartCrosshair,
  ChartTooltip,
  ChartTooltipContent,
  componentToString,
  type ChartConfig,
} from "~/components/ui/chart";
import { dayLabelFor, shortDay, yTick, type TrendSeries } from "~/utils/stats";

type Point = { day: string };

const props = defineProps<{
  title: string;
  series: TrendSeries[];
  data: Point[];
  emptyText?: string;
  additive?: boolean;
}>();

const config = computed<ChartConfig>(() =>
  Object.fromEntries(props.series.map((s) => [s.key, { label: s.label, color: s.color }])),
);
const value = (d: Point, key: string) => Number((d as Record<string, unknown>)[key] ?? 0);
const accessors = computed(() => props.series.map((s) => (d: Point) => value(d, s.key)));
const colors = computed(() => props.series.map((s) => s.color));
const showTotal = computed(() => props.additive || props.series.length === 1);
const total = computed(() =>
  props.data.reduce((sum, d) => sum + props.series.reduce((acc, s) => acc + value(d, s.key), 0), 0),
);
const isEmpty = computed(
  () => !!props.emptyText && !props.data.some((d) => props.series.some((s) => value(d, s.key) > 0)),
);
</script>

<template>
  <div class="flex flex-col rounded-lg border bg-card text-card-foreground">
    <div class="flex items-start justify-between gap-3 px-4 pt-3.5">
      <div class="min-w-0">
        <p class="truncate text-xs font-medium text-muted-foreground">{{ title }}</p>
        <p v-if="showTotal" class="mt-0.5 text-xl font-semibold tracking-tight tabular-nums">{{ total.toLocaleString() }}</p>
      </div>
      <div v-if="series.length > 1" class="flex flex-wrap items-center justify-end gap-x-3 gap-y-1 pt-0.5 text-xs text-muted-foreground">
        <span v-for="s in series" :key="s.key" class="flex items-center gap-1.5">
          <span class="size-2 rounded-[2px]" :style="{ backgroundColor: s.color }" />
          {{ s.label }}
        </span>
      </div>
    </div>
    <div class="px-2 pt-2 pb-2">
      <p v-if="isEmpty" class="flex h-40 items-center justify-center text-sm text-muted-foreground">{{ emptyText }}</p>
      <ChartContainer
        v-else
        :config="config"
        class="h-40 w-full"
        :style="{ '--vis-axis-grid-color': 'var(--border)', '--vis-dark-axis-grid-color': 'var(--border)', '--vis-axis-tick-label-font-size': '11px' }"
      >
        <VisXYContainer :data="data" :margin="{ top: 4, right: 8, bottom: 0, left: 0 }">
          <VisGroupedBar
            :x="(_d: Point, i: number) => i"
            :y="accessors"
            :color="colors"
            :rounded-corners="2"
            :bar-padding="series.length > 1 ? 0.1 : 0"
            :group-padding="series.length > 1 ? 0.2 : 0.25"
          />
          <VisAxis
            type="x"
            :x="(_d: Point, i: number) => i"
            :tick-format="(i: number) => shortDay(data[i]?.day)"
            :num-ticks="4"
            :grid-line="false"
            :domain-line="false"
            :tick-line="false"
          />
          <VisAxis
            type="y"
            :tick-format="yTick"
            :num-ticks="3"
            :grid-line="true"
            :domain-line="false"
            :tick-line="false"
          />
          <ChartTooltip />
          <ChartCrosshair :template="componentToString(config, ChartTooltipContent, { labelFormatter: dayLabelFor(data) })" />
        </VisXYContainer>
      </ChartContainer>
    </div>
  </div>
</template>
