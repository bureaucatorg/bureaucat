<script setup lang="ts">
import { FolderKanban, Users } from "lucide-vue-next";
import type { Workspace } from "~/types";

defineProps<{
  workspace: Workspace;
}>();
</script>

<template>
  <NuxtLink :to="`/workspaces/${workspace.workspace_key}`">
    <Card
      class="group h-full cursor-pointer border-border/50 bg-background/50 transition-all hover:border-amber-500/30 hover:shadow-lg hover:shadow-amber-500/5"
    >
      <CardHeader class="pb-3">
        <div class="flex items-start justify-between">
          <span
            class="flex size-10 items-center justify-center rounded-lg bg-muted font-mono text-sm font-semibold text-muted-foreground transition-colors group-hover:bg-amber-500/10 group-hover:text-amber-600 dark:group-hover:text-amber-500"
          >
            {{ workspace.workspace_key.slice(0, 2) }}
          </span>
          <Badge
            v-if="workspace.role"
            :variant="workspace.role === 'admin' ? 'default' : 'secondary'"
            class="text-xs capitalize"
          >
            {{ workspace.role }}
          </Badge>
        </div>
        <CardTitle class="mt-3 text-base font-semibold">{{ workspace.name }}</CardTitle>
        <span
          class="font-mono text-xs text-muted-foreground transition-colors group-hover:text-amber-600 dark:group-hover:text-amber-500"
        >
          {{ workspace.workspace_key }}
        </span>
      </CardHeader>
      <CardContent class="space-y-3 pt-0">
        <p v-if="workspace.description" class="line-clamp-2 text-sm leading-relaxed text-muted-foreground">
          {{ workspace.description }}
        </p>
        <p v-else class="text-sm italic text-muted-foreground/50">No description</p>
        <div class="flex items-center gap-4 text-xs text-muted-foreground">
          <span class="flex items-center gap-1">
            <FolderKanban class="size-3.5" />
            {{ workspace.project_count ?? 0 }} project{{ workspace.project_count === 1 ? "" : "s" }}
          </span>
          <span class="flex items-center gap-1">
            <Users class="size-3.5" />
            {{ workspace.member_count ?? 0 }} member{{ workspace.member_count === 1 ? "" : "s" }}
          </span>
        </div>
      </CardContent>
    </Card>
  </NuxtLink>
</template>
