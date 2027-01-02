<script setup lang="ts">
import { Sun, Moon, Monitor } from "lucide-vue-next";

type Mode = "light" | "dark" | "system";

const SWATCHES = ["#3B82F6", "#EAB308", "#F97316", "#EF4444"];

const colorMode = useColorMode();
const { scheme } = useColorScheme();

const modes = [
  { value: "light", label: "Light", icon: Sun },
  { value: "dark", label: "Dark", icon: Moon },
  { value: "system", label: "System", icon: Monitor },
] as const;

const current = computed(() => modes.find((m) => m.value === colorMode.preference) ?? modes[2]);

const open = ref(false);
const trigger = ref<{ $el: HTMLElement } | null>(null);
let openedByHover = false;
let hoverTimer: ReturnType<typeof setTimeout> | undefined;

function setMode(value: unknown) {
  if (value) colorMode.preference = value as Mode;
}

function cycle() {
  const i = modes.findIndex((m) => m.value === current.value.value);
  setMode(modes[(i + 1) % modes.length]!.value);
}

function onHover(event: PointerEvent, next: boolean) {
  if (event.pointerType === "touch") return;
  clearTimeout(hoverTimer);
  hoverTimer = setTimeout(
    () => {
      if (next && !open.value) openedByHover = true;
      open.value = next;
    },
    next ? 80 : 150
  );
}

// A mouse already has the popup open from hovering; touch and keyboard open it here.
function onClick(event: MouseEvent) {
  if ((event as PointerEvent).pointerType === "mouse") {
    cycle();
    return;
  }
  clearTimeout(hoverTimer);
  openedByHover = false;
  open.value = !open.value;
}

function onInteractOutside(event: Event) {
  if (trigger.value?.$el.contains(event.target as Node)) event.preventDefault();
}

function onOpenAutoFocus(event: Event) {
  if (openedByHover) event.preventDefault();
}

function onCloseAutoFocus(event: Event) {
  event.preventDefault();
  const active = document.activeElement;
  const focusWasInside = !active || active === document.body || (event.target as HTMLElement).contains(active);
  if (!openedByHover && focusWasInside) trigger.value?.$el.focus();
}

onBeforeUnmount(() => clearTimeout(hoverTimer));
</script>

<template>
  <Popover v-model:open="open">
    <PopoverAnchor as-child>
      <Button
        ref="trigger"
        variant="ghost"
        size="icon"
        class="size-9"
        aria-haspopup="dialog"
        :aria-expanded="open"
        :aria-label="`Theme: ${current.label}`"
        @click="onClick"
        @pointerenter="onHover($event, true)"
        @pointerleave="onHover($event, false)"
      >
        <component :is="current.icon" class="size-4" />
      </Button>
    </PopoverAnchor>
    <PopoverContent
      align="end"
      class="w-auto p-1"
      aria-label="Theme and color scheme"
      @pointerenter="onHover($event, true)"
      @pointerleave="onHover($event, false)"
      @interact-outside="onInteractOutside"
      @open-auto-focus="onOpenAutoFocus"
      @close-auto-focus="onCloseAutoFocus"
    >
      <ToggleGroup type="single" size="sm" :model-value="current.value" @update:model-value="setMode">
        <ToggleGroupItem v-for="mode in modes" :key="mode.value" :value="mode.value" :aria-label="mode.label" class="gap-1.5 px-2.5">
          <component :is="mode.icon" class="size-4" />
          {{ mode.label }}
        </ToggleGroupItem>
      </ToggleGroup>
      <Separator class="my-1" />
      <p id="color-scheme-label" class="px-2 pt-1 pb-1.5 text-xs font-medium text-muted-foreground">Color scheme</p>
      <RadioGroup v-model="scheme" aria-labelledby="color-scheme-label" class="gap-0">
        <label
          v-for="s in COLOR_SCHEMES"
          :key="s.value"
          class="flex cursor-pointer items-center gap-2.5 rounded-sm px-2 py-1.5 hover:bg-accent"
        >
          <RadioGroupItem :value="s.value" :aria-label="`${s.label}: ${s.description}`" />
          <span class="min-w-0 flex-1">
            <span class="block text-sm leading-tight">{{ s.label }}</span>
            <span class="block text-xs text-muted-foreground">{{ s.description }}</span>
          </span>
          <span class="flex gap-1" :data-color-scheme="s.value" aria-hidden="true">
            <span
              v-for="color in SWATCHES"
              :key="color"
              class="size-2.5 rounded-full"
              :style="{ backgroundColor: s.value === 'default' ? color : schemeColor(color) }"
            />
          </span>
        </label>
      </RadioGroup>
    </PopoverContent>
  </Popover>
</template>
