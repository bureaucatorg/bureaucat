<script setup lang="ts">
import type { Component } from "vue";
import {
  Car,
  Clock,
  Coffee,
  Flag,
  Hash,
  Lightbulb,
  Loader2,
  PawPrint,
  Search,
  Smile,
  Volleyball,
} from "lucide-vue-next";
import { Input } from "~/components/ui/input";
import { cn } from "~/lib/utils";
import { loadEmojiGroups, type EmojiEntry, type EmojiGroup, type EmojiGroupId } from "~/utils/emojiData";

const COLUMNS = 8;
const MAX_RESULTS = 160;

const ICONS: Record<EmojiGroupId | "recent", Component> = {
  recent: Clock,
  smileys: Smile,
  animals: PawPrint,
  food: Coffee,
  activity: Volleyball,
  travel: Car,
  objects: Lightbulb,
  symbols: Hash,
  flags: Flag,
};

const emit = defineEmits<{ select: [emoji: string] }>();

const { recent } = useRecentEmojis();

const groups = ref<EmojiGroup[]>([]);
const loading = ref(true);
const failed = ref(false);
const query = ref("");
const active = ref<string>("");
const scroller = ref<HTMLElement | null>(null);
const searchInput = ref<InstanceType<typeof Input> | null>(null);

const names = computed(() => {
  const m = new Map<string, string>();
  for (const g of groups.value) for (const e of g.emojis) m.set(e.emoji, e.name);
  return m;
});

const sections = computed(() => {
  const list: { id: string; name: string; emojis: EmojiEntry[] }[] = [];
  if (recent.value.length) {
    list.push({
      id: "recent",
      name: "Recent",
      emojis: recent.value.map((emoji) => ({ emoji, name: names.value.get(emoji) ?? emoji })),
    });
  }
  return list.concat(groups.value);
});

const tabs = computed(() => [
  { id: "recent", name: "Recent", disabled: !recent.value.length },
  ...groups.value.map((g) => ({ id: g.id, name: g.name, disabled: false })),
]);

const results = computed<EmojiEntry[]>(() => {
  const q = query.value.trim().toLowerCase();
  if (!q) return [];
  const out: EmojiEntry[] = [];
  for (const g of groups.value) {
    for (const e of g.emojis) {
      if (e.name.toLowerCase().includes(q)) out.push(e);
      if (out.length >= MAX_RESULTS) return out;
    }
  }
  return out;
});

onMounted(async () => {
  if (window.matchMedia("(pointer: fine)").matches) focusSearch();
  try {
    groups.value = await loadEmojiGroups();
  } catch {
    failed.value = true;
  } finally {
    loading.value = false;
  }
  active.value = sections.value[0]?.id ?? "";
});

function focusSearch() {
  (searchInput.value?.$el as HTMLInputElement | undefined)?.focus();
}

function sectionEl(id: string): HTMLElement | null {
  return scroller.value?.querySelector<HTMLElement>(`[data-section="${id}"]`) ?? null;
}

function onScroll() {
  if (query.value || !scroller.value) return;
  const top = scroller.value.scrollTop + 8;
  let current = sections.value[0]?.id ?? "";
  for (const s of sections.value) {
    const el = sectionEl(s.id);
    if (el && el.offsetTop <= top) current = s.id;
  }
  active.value = current;
}

async function jumpTo(id: string) {
  if (query.value) {
    query.value = "";
    await nextTick();
  }
  active.value = id;
  const el = sectionEl(id);
  if (scroller.value && el) scroller.value.scrollTo({ top: el.offsetTop });
}

function onGridKeydown(e: KeyboardEvent) {
  const step = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: COLUMNS, ArrowUp: -COLUMNS }[e.key];
  if (!step || !scroller.value) return;
  const buttons = Array.from(scroller.value.querySelectorAll<HTMLElement>("[data-emoji]"));
  const index = buttons.indexOf(document.activeElement as HTMLElement);
  if (index < 0) return;
  e.preventDefault();
  const next = index + step;
  if (next < 0) focusSearch();
  else buttons[Math.min(next, buttons.length - 1)]?.focus();
}

function onSearchKeydown(e: KeyboardEvent) {
  if (e.key === "Enter" && results.value[0]) {
    e.preventDefault();
    emit("select", results.value[0].emoji);
  } else if (e.key === "ArrowDown") {
    e.preventDefault();
    scroller.value?.querySelector<HTMLElement>("[data-emoji]")?.focus();
  }
}
</script>

<template>
  <div class="flex flex-col">
    <div class="flex border-b px-1" role="tablist" aria-label="Emoji categories">
      <button
        v-for="t in tabs"
        :key="t.id"
        type="button"
        role="tab"
        :title="t.name"
        :aria-label="t.name"
        :aria-selected="!query && active === t.id"
        :disabled="t.disabled || loading"
        :class="cn(
          'relative flex h-8 flex-1 items-center justify-center text-muted-foreground transition-colors hover:text-foreground disabled:pointer-events-none disabled:opacity-40',
          !query && active === t.id && 'text-foreground after:absolute after:inset-x-1 after:bottom-0 after:h-0.5 after:rounded-full after:bg-primary',
        )"
        @click="jumpTo(t.id)"
      >
        <component :is="ICONS[t.id as keyof typeof ICONS]" class="size-4" />
      </button>
    </div>

    <div class="relative px-2 py-2">
      <Search class="pointer-events-none absolute left-4.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
      <Input
        ref="searchInput"
        v-model="query"
        placeholder="Search emoji"
        aria-label="Search emoji"
        class="h-8 rounded-full border-0 bg-muted pl-8 shadow-none focus-visible:ring-1 focus-visible:ring-ring/40"
        @keydown="onSearchKeydown"
      />
    </div>

    <div
      ref="scroller"
      class="relative h-72 overflow-y-auto overscroll-contain px-2 pb-2 [scrollbar-gutter:stable] [scrollbar-width:thin]"
      @scroll.passive="onScroll"
      @keydown="onGridKeydown"
    >
      <div v-if="loading" class="flex justify-center py-10">
        <Loader2 class="size-4 animate-spin text-muted-foreground" />
      </div>
      <p v-else-if="failed" class="py-10 text-center text-sm text-muted-foreground">
        Couldn't load emojis
      </p>

      <template v-else-if="query">
        <div v-if="results.length" class="grid grid-cols-8 gap-0.5">
          <button
            v-for="e in results"
            :key="e.emoji"
            type="button"
            data-emoji
            :title="e.name"
            :aria-label="e.name"
            class="flex aspect-square items-center justify-center rounded-lg text-[1.375rem] leading-none transition-colors hover:bg-accent focus-visible:bg-accent focus-visible:outline-none"
            @click="emit('select', e.emoji)"
          >
            {{ e.emoji }}
          </button>
        </div>
        <p v-else class="py-10 text-center text-sm text-muted-foreground">No emoji found</p>
      </template>

      <template v-else>
        <section v-for="s in sections" :key="s.id" :data-section="s.id" :aria-label="s.name">
          <h3 class="sticky top-0 z-10 bg-popover pb-1.5 pt-2 text-xs font-medium text-muted-foreground">
            {{ s.name }}
          </h3>
          <div class="grid grid-cols-8 gap-0.5">
            <button
              v-for="e in s.emojis"
              :key="e.emoji"
              type="button"
              data-emoji
              :title="e.name"
              :aria-label="e.name"
              class="flex aspect-square items-center justify-center rounded-lg text-[1.375rem] leading-none transition-colors hover:bg-accent focus-visible:bg-accent focus-visible:outline-none"
              @click="emit('select', e.emoji)"
            >
              {{ e.emoji }}
            </button>
          </div>
        </section>
      </template>
    </div>
  </div>
</template>
