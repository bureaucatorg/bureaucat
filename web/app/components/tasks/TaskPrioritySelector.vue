<script setup lang="ts">
import { Check, ChevronDown } from "lucide-vue-next";
import { PRIORITY_LABELS } from "~/types";

const props = withDefaults(
  defineProps<{
    modelValue: number;
    disabled?: boolean;
    dense?: boolean;
  }>(),
  { dense: false }
);

const emit = defineEmits<{
  "update:modelValue": [value: number];
}>();

const open = ref(false);

const options = Object.entries(PRIORITY_LABELS).map(([value, info]) => ({
  value: parseInt(value),
  label: info.label,
  color: info.color,
}));

const current = computed(() => PRIORITY_LABELS[props.modelValue] || PRIORITY_LABELS[0]!);

function select(value: number) {
  open.value = false;
  if (value !== props.modelValue) emit("update:modelValue", value);
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        variant="ghost"
        role="combobox"
        class="h-auto gap-1.5 px-0 py-0 font-medium hover:bg-transparent"
        :class="dense && 'text-xs'"
        :disabled="disabled"
      >
        <span
          class="rounded-full ring-offset-1 ring-offset-background"
          :class="dense ? 'size-2.5 ring-1.5' : 'size-3 ring-2'"
          :style="{ backgroundColor: schemeColor(current.color), '--tw-ring-color': schemeColor(current.color) }"
        />
        {{ current.label }}
        <ChevronDown class="opacity-50" :class="dense ? 'size-3' : 'size-3.5'" />
      </Button>
    </PopoverTrigger>
    <PopoverContent align="end" class="w-48 p-0">
      <Command>
        <CommandInput placeholder="Search priority..." />
        <CommandList>
          <CommandEmpty>No priority found.</CommandEmpty>
          <CommandGroup>
            <CommandItem
              v-for="p in options"
              :key="p.value"
              :value="p.label"
              @select="select(p.value)"
            >
              <span class="size-2 shrink-0 rounded-full" :style="{ backgroundColor: schemeColor(p.color) }" />
              <span class="truncate">{{ p.label }}</span>
              <Check v-if="p.value === modelValue" class="ml-auto size-3.5" />
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>
    </PopoverContent>
  </Popover>
</template>
