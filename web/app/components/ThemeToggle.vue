<script setup lang="ts">
import { Sun, Moon, Monitor } from "lucide-vue-next";

type Mode = "light" | "dark" | "system";

const colorMode = useColorMode();

const modes = [
  { value: "light", label: "Light", icon: Sun },
  { value: "dark", label: "Dark", icon: Moon },
  { value: "system", label: "System", icon: Monitor },
] as const;

const current = computed(() => modes.find((m) => m.value === colorMode.preference) ?? modes[2]);

function setMode(value: unknown) {
  if (value) colorMode.preference = value as Mode;
}

// Hover cards don't open on touch, so a click cycles through the modes.
function cycle() {
  const i = modes.findIndex((m) => m.value === current.value.value);
  setMode(modes[(i + 1) % modes.length]!.value);
}
</script>

<template>
  <HoverCard :open-delay="80" :close-delay="150">
    <HoverCardTrigger as-child>
      <Button variant="ghost" size="icon" class="size-9" :aria-label="`Theme: ${current.label}. Click to switch`" @click="cycle">
        <component :is="current.icon" class="size-4" />
      </Button>
    </HoverCardTrigger>
    <HoverCardContent align="end" class="w-auto p-1">
      <ToggleGroup type="single" size="sm" :model-value="current.value" @update:model-value="setMode">
        <ToggleGroupItem v-for="mode in modes" :key="mode.value" :value="mode.value" :aria-label="mode.label" class="gap-1.5 px-2.5">
          <component :is="mode.icon" class="size-4" />
          {{ mode.label }}
        </ToggleGroupItem>
      </ToggleGroup>
    </HoverCardContent>
  </HoverCard>
</template>
