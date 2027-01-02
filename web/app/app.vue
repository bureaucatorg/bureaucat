<script setup lang="ts">
import { Toaster as Sonner } from "@/components/ui/sonner";

const { isAuthenticated } = useAuth();
const { visible: assistantOpen, reset: resetAssistant } = useAssistant();
const { width: assistantWidth } = useAssistantWidth();
const { docked: taskPanelDocked } = useTaskPanelDocked();
const { width: taskPanelWidth } = useTaskPanelWidth();

watch(isAuthenticated, (authed) => {
  if (!authed) resetAssistant();
});
</script>

<template>
  <div class="isolate min-h-screen bg-background text-foreground" :style="{ '--assistant-width': `${assistantWidth}px`, '--task-panel-width': taskPanelDocked ? `${taskPanelWidth}px` : '0px' }">
    <SnowBackground />
    <a href="#main-content" class="skip-to-main">Skip to main content</a>
    <NuxtRouteAnnouncer />
    <Sidebar v-if="isAuthenticated" />
    <AssistantPanel v-if="isAuthenticated" />
    <!-- --app-inset is the width taken by the rail + docked assistant + docked task panel; full-bleed sections use it. -->
    <div
      class="pl-[var(--inset-left)] pr-[var(--task-panel-width)] [--app-inset:calc(var(--inset-left)+var(--task-panel-width))]"
      :class="!isAuthenticated ? '[--inset-left:0px]' : assistantOpen ? '[--inset-left:3rem] md:[--inset-left:calc(3rem+var(--assistant-width))]' : '[--inset-left:3rem]'"
    >
      <NuxtPage />
    </div>
    <TaskPanel v-if="isAuthenticated" />
    <Sonner
      position="top-right"
      :expand="true"
      rich-colors
      :toast-options="{ class: '[&_[data-title]]:break-words [&_[data-description]]:break-words' }"
    />
  </div>
</template>
