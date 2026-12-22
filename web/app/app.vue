<script setup lang="ts">
import { Toaster as Sonner } from "@/components/ui/sonner";

const { isAuthenticated, user } = useAuth();
const { open, enabled, demo, reset: resetAssistant } = useAssistant();
const { width: assistantWidth } = useAssistantWidth();
const assistantOpen = computed(() => open.value && (enabled.value || demo.value || user.value?.user_type === "admin"));

watch(isAuthenticated, (authed) => {
  if (!authed) resetAssistant();
});
</script>

<template>
  <div class="isolate min-h-screen bg-background text-foreground" :style="{ '--assistant-width': `${assistantWidth}px` }">
    <SnowBackground />
    <a href="#main-content" class="skip-to-main">Skip to main content</a>
    <NuxtRouteAnnouncer />
    <Sidebar v-if="isAuthenticated" />
    <AssistantPanel v-if="isAuthenticated" />
    <!-- --app-inset is the width taken by the rail (+ docked assistant); full-bleed sections use it. -->
    <div
      class="pl-[var(--app-inset)]"
      :class="!isAuthenticated ? '[--app-inset:0px]' : assistantOpen ? '[--app-inset:3rem] md:[--app-inset:calc(3rem+var(--assistant-width))]' : '[--app-inset:3rem]'"
    >
      <NuxtPage />
    </div>
    <Sonner
      position="top-right"
      :expand="true"
      rich-colors
      :toast-options="{ class: '[&_[data-title]]:break-words [&_[data-description]]:break-words' }"
    />
  </div>
</template>
