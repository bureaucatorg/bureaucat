<script setup lang="ts">
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "~/components/ui/command";
import type { RankItem } from "~/utils/stats";

const props = defineProps<{
  title: string;
  items: RankItem[];
  emptyText: string;
  placeholder: string;
  note?: string;
}>();

const max = computed(() => Math.max(1, ...props.items.map((i) => i.value)));
</script>

<template>
  <div class="flex flex-col overflow-hidden rounded-lg border bg-card text-card-foreground">
    <div class="flex items-baseline justify-between gap-3 px-4 pt-3.5 pb-2">
      <p class="text-xs font-medium text-muted-foreground">{{ title }}</p>
      <p v-if="note" class="text-xs text-muted-foreground">{{ note }}</p>
    </div>
    <p v-if="!items.length" class="flex h-48 items-center justify-center border-t text-sm text-muted-foreground">
      {{ emptyText }}
    </p>
    <Command v-else class="rounded-none bg-transparent">
      <div class="border-t [&_[data-slot=command-input-wrapper]]:px-4">
        <CommandInput :auto-focus="false" :placeholder="placeholder" class="h-9" />
      </div>
      <CommandList class="max-h-[20.75rem] p-1.5">
        <CommandEmpty class="py-8 text-xs text-muted-foreground">No matches</CommandEmpty>
        <CommandGroup class="p-0">
          <CommandItem
            v-for="item in items"
            :key="item.key"
            :value="item.key"
            class="relative h-8 gap-3 overflow-hidden px-2.5 py-0"
          >
            <span
              class="pointer-events-none absolute inset-y-0.5 left-0 rounded-sm bg-[var(--viz-1)]/12"
              :style="{ width: `${(item.value / max) * 100}%` }"
            />
            <span class="relative min-w-0 flex-1 truncate">
              <span v-if="item.prefix" class="mr-2 font-mono text-xs text-muted-foreground">{{ item.prefix }}</span>
              <span>{{ item.label }}</span>
            </span>
            <span class="relative shrink-0 text-xs font-medium tabular-nums">{{ item.value.toLocaleString() }}</span>
          </CommandItem>
        </CommandGroup>
      </CommandList>
    </Command>
  </div>
</template>
