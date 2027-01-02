<script setup lang="ts">
import { ArrowRight, Zap } from "lucide-vue-next";
import type { ActivityLogEntry, ProjectMember, ProjectState, Task, WorkflowTransitionConfig } from "~/types";
import { STATE_TYPE_COLORS } from "~/types";

const props = defineProps<{
  task: Task;
  states: ProjectState[];
  members: ProjectMember[];
  activities: ActivityLogEntry[];
  canEdit: boolean;
  disabled?: boolean;
}>();

const emit = defineEmits<{
  move: [stateId: string];
}>();

const { workflows, getWorkflow } = useWorkflow();
const { user } = useAuth();
watch(
  () => props.task.project_key,
  (key) => {
    if (key) getWorkflow(key);
  },
  { immediate: true }
);

const workflow = computed(() => {
  const wf = workflows[props.task.project_key];
  return wf?.enabled ? wf : null;
});

const stateById = computed(() => new Map(props.states.map((s) => [s.id, s])));

// Mirrors CountVisitedStates on the server.
const visited = computed(() => {
  const ids = new Set<string>();
  for (const a of props.activities) {
    if (a.activity_type !== "task_created" && a.activity_type !== "state_changed" && a.activity_type !== "task_moved") continue;
    const id = (a.new_value as { state_id?: string } | null)?.state_id;
    if (id) ids.add(id);
  }
  ids.add(props.task.state_id);
  return ids;
});

function memberName(id: string) {
  if (id === user.value?.id) return "you";
  const m = props.members.find((x) => x.user_id === id);
  return m ? `${m.first_name} ${m.last_name}`.trim() || m.username : "unknown user";
}

function stateName(id: string) {
  return stateById.value.get(id)?.name ?? "unknown state";
}

interface WhoPart {
  text: string;
  me?: boolean;
}

function whoParts(t: WorkflowTransitionConfig): WhoPart[] {
  if (t.is_auto) {
    const missing = t.required_state_ids.filter((id) => !visited.value.has(id));
    return [{ text: missing.length ? `Auto, needs ${missing.map(stateName).join(" + ")}` : "Auto, requirements met" }];
  }
  const me = user.value?.id;
  const parts: WhoPart[] = t.mover_ids.includes(me ?? "") ? [{ text: "You", me: true }] : [];
  for (const id of t.mover_ids) if (id !== me) parts.push({ text: memberName(id) });
  if (t.allow_assignees) {
    const mine = props.task.assignees?.some((a) => a.user_id === me);
    parts.push({ text: mine ? "Assignees (you)" : "Assignees" });
  }
  if (t.allow_creator) parts.push({ text: `Creator (${memberName(props.task.created_by)})` });
  return parts.length ? parts : [{ text: "Any member" }];
}

const steps = computed(() => {
  const wf = workflow.value;
  if (!wf) return [];
  return wf.transitions
    .filter((t) => t.from_state_id === props.task.state_id && stateById.value.has(t.to_state_id))
    .map((t) => {
      const to = stateById.value.get(t.to_state_id)!;
      return {
        key: t.to_state_id,
        auto: t.is_auto,
        name: to.name,
        color: to.color || STATE_TYPE_COLORS[to.state_type] || "#6B7280",
        who: whoParts(t),
        mine: props.canEdit && canUseTransition(t, props.task, user.value?.id),
      };
    })
    .sort((a, b) => Number(a.auto) - Number(b.auto) || Number(b.mine) - Number(a.mine));
});
</script>

<template>
  <div v-if="workflow" class="mt-3 rounded-md bg-muted/50 px-2.5 py-2">
    <p class="mb-1.5 text-xs text-muted-foreground">Can move to</p>
    <p v-if="steps.length === 0" class="text-xs italic text-muted-foreground">Nothing, this is a final state</p>
    <ul v-else class="space-y-2">
      <li v-for="step in steps" :key="step.key" class="relative text-xs" :class="{ 'pr-8': step.mine }">
        <p class="flex items-start gap-2">
          <span class="mt-1 size-2 shrink-0 rounded-full" :style="{ backgroundColor: schemeColor(step.color) }" />
          <span class="break-words" :class="{ 'font-medium': step.mine }">{{ step.name }}</span>
          <Zap v-if="step.auto" class="mt-0.5 size-3 shrink-0 text-muted-foreground" />
        </p>
        <p class="mt-0.5 pl-4 text-[11px] leading-4 text-muted-foreground" :class="{ italic: step.auto }">
          <template v-for="(part, i) in step.who" :key="i">
            <span :class="{ 'whitespace-nowrap': !step.auto, 'text-foreground': part.me }">{{ part.text }}{{ i < step.who.length - 1 ? "," : "" }}</span>{{ " " }}
          </template>
        </p>
        <Button
          v-if="step.mine"
          variant="ghost"
          size="icon"
          class="absolute right-0 top-1/2 size-7 -translate-y-1/2 text-muted-foreground hover:text-foreground"
          :title="`Move to ${step.name}`"
          :aria-label="`Move to ${step.name}`"
          :disabled="disabled"
          @click="emit('move', step.key)"
        >
          <ArrowRight class="size-3.5" />
        </Button>
      </li>
    </ul>
  </div>
</template>
