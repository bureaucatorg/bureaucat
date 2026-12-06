<script setup lang="ts">
import { ChevronDown } from "lucide-vue-next";
import { ESTIMATE_MAX, ESTIMATE_PRESETS, formatEstimate, parseEstimateInput } from "~/types";

const props = withDefaults(
  defineProps<{
    modelValue: number | null | undefined;
    disabled?: boolean;
    dense?: boolean;
  }>(),
  { dense: false }
);

const emit = defineEmits<{
  "update:modelValue": [value: number | null];
}>();

const open = ref(false);
const draft = ref("");

watch(open, (isOpen) => {
  if (isOpen) draft.value = props.modelValue == null ? "" : String(props.modelValue);
});

const draftValue = computed(() => parseEstimateInput(draft.value));

function select(value: number | null) {
  open.value = false;
  if (value !== (props.modelValue ?? null)) emit("update:modelValue", value);
}

function applyDraft() {
  if (draftValue.value !== undefined) select(draftValue.value);
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        variant="ghost"
        class="h-auto gap-1.5 px-0 py-0 font-medium hover:bg-transparent"
        :class="[dense && 'text-xs', modelValue == null && 'text-muted-foreground']"
        :disabled="disabled"
      >
        {{ modelValue == null ? "None" : formatEstimate(modelValue) }}
        <ChevronDown class="opacity-50" :class="dense ? 'size-3' : 'size-3.5'" />
      </Button>
    </PopoverTrigger>
    <PopoverContent align="end" class="w-56 space-y-3 p-3">
      <div class="grid grid-cols-4 gap-1.5">
        <Button
          v-for="n in ESTIMATE_PRESETS"
          :key="n"
          size="sm"
          :variant="n === modelValue ? 'default' : 'outline'"
          class="h-8 tabular-nums"
          @click="select(n)"
        >
          {{ n }}
        </Button>
      </div>
      <form class="flex gap-1.5" @submit.prevent="applyDraft">
        <Input
          v-model="draft"
          inputmode="numeric"
          :placeholder="`0–${ESTIMATE_MAX}`"
          class="h-8 tabular-nums"
          :aria-invalid="draftValue === undefined"
        />
        <Button type="submit" size="sm" class="h-8" :disabled="draftValue === undefined">Set</Button>
      </form>
      <Button
        v-if="modelValue != null"
        variant="ghost"
        size="sm"
        class="h-8 w-full text-muted-foreground"
        @click="select(null)"
      >
        Clear estimate
      </Button>
    </PopoverContent>
  </Popover>
</template>
