<script setup lang="ts">
import SiteHeader from "./SiteHeader.vue";
import SiteFooter from "./SiteFooter.vue";

defineProps<{ eyebrow: string; title: string; meta?: string }>();
</script>

<template>
  <div class="flex min-h-screen flex-col bg-paper">
    <SiteHeader />
    <main class="prose-page mx-auto w-full max-w-3xl flex-1 px-4 pt-14 pb-24 md:px-6 md:pt-20">
      <p class="font-mono text-[11px] font-medium tracking-[0.2em] text-amber-700 uppercase dark:text-amber-400">{{ eyebrow }}</p>
      <h1 class="mt-4 text-4xl font-bold tracking-[-0.03em] md:text-5xl">{{ title }}</h1>
      <p v-if="meta" class="mt-3 text-sm text-muted-foreground">{{ meta }}</p>
      <slot />
    </main>
    <SiteFooter />
  </div>
</template>

<style>
.prose-page {
  line-height: 1.7;
}
.prose-page > p,
.prose-page > ul,
.prose-page > pre {
  margin-top: 1.25rem;
}
.prose-page h2 {
  margin-top: 2.75rem;
  font-size: 1.375rem;
  font-weight: 600;
  letter-spacing: -0.015em;
}
.prose-page h2 + * {
  margin-top: 0.75rem;
}
.prose-page ul {
  padding-left: 1.25rem;
  list-style: disc;
}
.prose-page li + li {
  margin-top: 0.4rem;
}
.prose-page li::marker {
  color: var(--muted-foreground);
}
.prose-page a {
  text-decoration: underline;
  text-decoration-color: color-mix(in oklch, currentColor 35%, transparent);
  text-underline-offset: 4px;
  transition: text-decoration-color 0.15s;
}
.prose-page a:hover {
  text-decoration-color: currentColor;
}
.prose-page code {
  font-family: var(--font-mono);
  font-size: 0.875em;
  border-radius: 0.25rem;
  background: var(--muted);
  padding: 0.1em 0.35em;
}
.prose-page pre {
  overflow-x: auto;
  border: 1px solid var(--border);
  border-radius: 0.5rem;
  background: var(--muted);
  padding: 1rem 1.125rem;
  font-size: 0.875rem;
  line-height: 1.6;
}
.prose-page pre code {
  background: none;
  padding: 0;
  font-size: inherit;
}
</style>
