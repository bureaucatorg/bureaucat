<script setup lang="ts">
import type { ProjectMember, WorkflowTransitionConfig } from "~/types";

// transition is the editor's draft object; edits here change the draft in place.
const props = defineProps<{
  transition: WorkflowTransitionConfig;
  members: ProjectMember[];
  editable: boolean;
}>();

const transition = computed(() => props.transition);
</script>

<template>
  <div class="space-y-5">
    <MemberSelector
      v-model="transition.mover_ids"
      :members="members"
      multi
      label="People"
      add-label="Add person"
      empty-label="No one specific"
      :disabled="!editable"
    />

    <div class="space-y-3">
      <label class="flex items-center gap-2 text-sm">
        <Checkbox v-model="transition.allow_assignees" :disabled="!editable" />
        The task's assignees
      </label>
      <label class="flex items-center gap-2 text-sm">
        <Checkbox v-model="transition.allow_creator" :disabled="!editable" />
        The task's creator
      </label>
    </div>
  </div>
</template>
