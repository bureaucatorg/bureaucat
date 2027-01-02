<script setup lang="ts">
import { useEventListener } from "@vueuse/core";

const props = defineProps<{
  sections: readonly { id: string; label: string }[];
  label: string;
}>();

const activeSection = ref(props.sections[0]?.id);

function updateActiveSection() {
  const atBottom = window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4;
  if (atBottom && window.scrollY > 0) {
    activeSection.value = props.sections.at(-1)?.id;
    return;
  }
  let current = props.sections[0]?.id;
  for (const s of props.sections) {
    const el = document.getElementById(s.id);
    if (el && el.getBoundingClientRect().top <= 140) current = s.id;
  }
  activeSection.value = current;
}

function scrollToSection(id: string) {
  document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" });
  history.replaceState(history.state, "", `#${id}`);
}

useEventListener(window, "scroll", updateActiveSection, { passive: true });
onMounted(updateActiveSection);
</script>

<template>
  <nav
    :aria-label="label"
    class="sticky top-12 z-30 -mx-6 mb-6 flex gap-1 overflow-x-auto border-b bg-background/95 px-6 py-2 backdrop-blur lg:top-20 lg:mx-0 lg:mb-0 lg:flex-col lg:self-start lg:overflow-visible lg:border-0 lg:bg-transparent lg:p-0 lg:backdrop-blur-none"
  >
    <a
      v-for="s in sections"
      :key="s.id"
      :href="`#${s.id}`"
      :aria-current="activeSection === s.id ? 'true' : undefined"
      class="shrink-0 rounded-md px-2.5 py-1.5 text-sm transition-colors"
      :class="activeSection === s.id ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground hover:text-foreground'"
      @click.prevent="scrollToSection(s.id)"
    >
      {{ s.label }}
    </a>
  </nav>
</template>
