<script setup lang="ts">
import { Plus, SmilePlus } from "lucide-vue-next";
import type { HTMLAttributes } from "vue";
import { Button } from "~/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "~/components/ui/popover";
import { cn } from "~/lib/utils";
import { QUICK_REACTIONS } from "~/utils/emojiData";

const props = defineProps<{
  selected?: string[];
  disabled?: boolean;
  triggerClass?: HTMLAttributes["class"];
}>();

const emit = defineEmits<{ select: [emoji: string] }>();

const { remember } = useRecentEmojis();

const open = ref(false);
const showAll = ref(false);

watch(open, (v) => {
  if (!v) showAll.value = false;
});

function pick(emoji: string) {
  open.value = false;
  remember(emoji);
  emit("select", emoji);
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        variant="ghost"
        size="sm"
        aria-label="Add reaction"
        title="Add reaction"
        :disabled="disabled"
        :class="cn('h-6 w-6 p-0 text-muted-foreground', props.triggerClass)"
      >
        <SmilePlus class="size-3.5" />
      </Button>
    </PopoverTrigger>
    <PopoverContent align="start" :class="showAll ? 'w-[min(20rem,calc(100vw-1rem))] overflow-hidden p-0' : 'w-auto p-1'">
      <EmojiPicker v-if="showAll" @select="pick" />
      <div v-else class="flex items-center gap-0.5">
        <button
          v-for="e in QUICK_REACTIONS"
          :key="e"
          type="button"
          :aria-label="`React with ${e}`"
          :aria-pressed="selected?.includes(e) ?? false"
          :class="cn(
            'flex size-8 items-center justify-center rounded-md text-lg leading-none transition-colors hover:bg-accent',
            selected?.includes(e) && 'bg-accent',
          )"
          @click="pick(e)"
        >
          {{ e }}
        </button>
        <button
          type="button"
          aria-label="More emojis"
          title="More emojis"
          class="flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          @click="showAll = true"
        >
          <Plus class="size-4" />
        </button>
      </div>
    </PopoverContent>
  </Popover>
</template>
