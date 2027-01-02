<script setup lang="ts">
import { ArrowRight, Trash2 } from "lucide-vue-next";
import type { ProjectMember, ProjectState, WorkflowTransitionConfig } from "~/types";

// transition is the editor's draft object; edits here change the draft in place.
const props = defineProps<{
  transition: WorkflowTransitionConfig;
  from?: ProjectState;
  to?: ProjectState;
  states: ProjectState[];
  members: ProjectMember[];
  editable: boolean;
}>();

const emit = defineEmits<{ remove: [] }>();

const transition = computed(() => props.transition);

const open = computed(
  () => transition.value.mover_ids.length === 0 && !transition.value.allow_assignees && !transition.value.allow_creator
);

function setAuto(on: boolean | "indeterminate") {
  const t = transition.value;
  t.is_auto = on === true;
  t.required_state_ids = [];
  if (t.is_auto) {
    t.mover_ids = [];
    t.allow_assignees = false;
    t.allow_creator = false;
  }
}

function toggleRequired(id: string, on: boolean | "indeterminate") {
  const t = transition.value;
  t.required_state_ids = on === true ? [...t.required_state_ids, id] : t.required_state_ids.filter((x) => x !== id);
}
</script>

<template>
  <div class="space-y-5">
    <div class="space-y-1">
      <h3 class="flex flex-wrap items-center gap-1.5 font-medium">
        <span class="size-2.5 rounded-full" :style="{ backgroundColor: schemeColor(from?.color) }" />
        {{ from?.name }}
        <ArrowRight class="size-3.5 text-muted-foreground" />
        <span class="size-2.5 rounded-full" :style="{ backgroundColor: schemeColor(to?.color) }" />
        {{ to?.name }}
      </h3>
      <p v-if="!transition.is_auto" class="text-xs text-muted-foreground">
        {{ open ? "Any project member can make this move." : "Only the people below can make this move." }}
      </p>
    </div>

    <label class="flex items-start gap-2 text-sm">
      <Checkbox :model-value="transition.is_auto" :disabled="!editable" class="mt-0.5" @update:model-value="setAuto" />
      <span>
        Automatic
        <span class="block text-xs text-muted-foreground">
          Nobody makes this move by hand. A task moved into {{ from?.name }} moves on by itself once it has been in every
          state below, at any point.
        </span>
      </span>
    </label>

    <div v-if="transition.is_auto" class="space-y-2">
      <p class="text-sm font-medium">Required states</p>
      <div class="space-y-2">
        <label v-for="s in states" :key="s.id" class="flex items-center gap-2 text-sm">
          <Checkbox
            :model-value="transition.required_state_ids.includes(s.id)"
            :disabled="!editable"
            @update:model-value="(v) => toggleRequired(s.id, v)"
          />
          <span class="size-2 rounded-full" :style="{ backgroundColor: schemeColor(s.color) }" />
          {{ s.name }}
        </label>
      </div>
      <p v-if="transition.required_state_ids.length === 0" class="text-xs text-amber-600 dark:text-amber-400">
        Pick at least one state.
      </p>
    </div>

    <template v-else>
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
    </template>

    <Button v-if="editable" variant="outline" size="sm" class="gap-1.5 text-destructive" @click="emit('remove')">
      <Trash2 class="size-3.5" />
      Remove transition
    </Button>
  </div>
</template>
