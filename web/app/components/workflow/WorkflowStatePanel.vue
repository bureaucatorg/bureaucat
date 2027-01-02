<script setup lang="ts">
import { AlertTriangle } from "lucide-vue-next";
import type { ProjectMember, ProjectState, WorkflowStateConfig, WorkflowTransitionConfig } from "~/types";

// config is the editor's draft object; edits here change the draft in place.
const props = defineProps<{
  config: WorkflowStateConfig;
  state?: ProjectState;
  members: ProjectMember[];
  warning?: string;
  editable: boolean;
  fromAny?: WorkflowTransitionConfig;
}>();

const emit = defineEmits<{ toggleFromAny: [on: boolean] }>();

const config = computed(() => props.config);
</script>

<template>
  <div class="space-y-5">
    <div class="space-y-1">
      <div class="flex items-center gap-2">
        <span class="size-2.5 rounded-full" :style="{ backgroundColor: schemeColor(state?.color) }" />
        <h3 class="font-medium">{{ state?.name }}</h3>
      </div>
      <p class="text-xs capitalize text-muted-foreground">{{ state?.state_type }} state</p>
    </div>

    <p v-if="warning" class="flex items-start gap-2 text-xs text-amber-600 dark:text-amber-400">
      <AlertTriangle class="mt-0.5 size-3.5 shrink-0" />
      {{ warning }}
    </p>

    <label class="flex items-start gap-2 text-sm">
      <Checkbox v-model="config.is_entry" :disabled="!editable" class="mt-0.5" />
      <span>
        Entry state
        <span class="block text-xs text-muted-foreground">New tasks can start here.</span>
      </span>
    </label>

    <div class="space-y-4">
      <label class="flex items-start gap-2 text-sm">
        <Checkbox
          :model-value="!!fromAny"
          :disabled="!editable"
          class="mt-0.5"
          @update:model-value="(v) => emit('toggleFromAny', v === true)"
        />
        <span>
          Reachable from any state
          <span class="block text-xs text-muted-foreground">
            Tasks can move here from every state, including ones added later. An arrow drawn into this state overrides
            this for the state it starts from.
          </span>
        </span>
      </label>
      <div v-if="fromAny" class="space-y-3 border-l pl-4">
        <p class="text-xs text-muted-foreground">
          {{
            fromAny.mover_ids.length || fromAny.allow_assignees || fromAny.allow_creator
              ? "Only the people below can make this move."
              : "Any project member can make this move. Pick people to limit it."
          }}
        </p>
        <WorkflowMovers :transition="fromAny" :members="members" :editable="editable" />
      </div>
    </div>

    <div class="space-y-2">
      <MemberSelector
        v-model="config.add_assignees"
        :members="members"
        multi
        label="Assign on entry"
        add-label="Add person"
        empty-label="Nobody"
        :disabled="!editable"
      />
      <p class="text-xs text-muted-foreground">Added alongside the task's current assignees.</p>
    </div>

    <div class="space-y-2">
      <MemberSelector
        v-model="config.remove_assignees"
        :members="members"
        multi
        label="Unassign on entry"
        add-label="Add person"
        empty-label="Nobody"
        :disabled="!editable"
      />
    </div>
  </div>
</template>
