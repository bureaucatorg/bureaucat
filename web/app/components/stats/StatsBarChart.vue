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
import { categoryLabelFor, yTick, type StatsBar } from "~/utils/stats";

defineProps<{
  title: string;
  bars: StatsBar[];
  emptyText: string;
}>();

const config: ChartConfig = { count: { label: "Tasks" } };
</script>

<template>
  <div class="flex flex-col rounded-lg border bg-card text-card-foreground">
    <p class="px-4 pt-3.5 text-xs font-medium text-muted-foreground">{{ title }}</p>
    <div class="px-2 pt-2 pb-2">
      <ChartContainer
        v-if="bars.length"
        :config="config"
        class="h-48 w-full"
        :style="{ '--vis-axis-grid-color': 'var(--border)', '--vis-dark-axis-grid-color': 'var(--border)', '--vis-axis-tick-label-font-size': '11px' }"
      >
        <VisXYContainer :data="bars" :margin="{ top: 8, right: 8, bottom: 0, left: 0 }">
          <VisGroupedBar
            :x="(_d: StatsBar, i: number) => i"
            :y="(d: StatsBar) => d.count"
            :color="(d: StatsBar) => d.fill"
            :rounded-corners="3"
            :bar-padding="0.55"
            :group-max-width="40"
          />
          <VisAxis
            type="x"
            :x="(_d: StatsBar, i: number) => i"
            :tick-format="(i: number) => bars[i]?.label ?? ''"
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
          <ChartCrosshair :template="componentToString(config, ChartTooltipContent, { labelFormatter: categoryLabelFor(bars) })" />
        </VisXYContainer>
      </ChartContainer>
      <p v-else class="flex h-48 items-center justify-center text-sm text-muted-foreground">{{ emptyText }}</p>
    </div>
  </div>
</template>
