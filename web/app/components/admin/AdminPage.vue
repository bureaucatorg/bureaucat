<script setup lang="ts">
import { ChevronRight } from "lucide-vue-next";

withDefaults(defineProps<{
  title: string;
  description?: string;
  breadcrumb?: boolean;
}>(), { breadcrumb: true });
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <Navbar />

    <main id="main-content" class="flex-1">
      <div class="border-b">
        <div class="mx-auto flex max-w-6xl flex-wrap items-end justify-between gap-4 px-6 py-6">
          <div class="min-w-0">
            <nav v-if="breadcrumb" aria-label="Breadcrumb" class="mb-2 flex items-center gap-1 text-xs text-muted-foreground">
              <NuxtLink to="/admin" class="transition-colors hover:text-foreground">Admin</NuxtLink>
              <ChevronRight class="size-3" />
              <span class="text-foreground">{{ title }}</span>
            </nav>
            <h1 class="text-2xl font-semibold tracking-tight">{{ title }}</h1>
            <p v-if="description" class="mt-1 text-sm text-muted-foreground">{{ description }}</p>
          </div>
          <div v-if="$slots.actions" class="flex flex-wrap items-center gap-2">
            <slot name="actions" />
          </div>
        </div>
      </div>

      <div class="mx-auto max-w-6xl px-6 py-6 sm:py-8">
        <slot />
      </div>
    </main>
  </div>
</template>
