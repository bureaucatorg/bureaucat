<script setup lang="ts" generic="T extends Subtask">
import { NuxtLink } from "#components";
import { Loader2, Maximize2, X } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Subtask, ProjectState, ProjectMember, ProjectLabel } from "~/types";

const props = withDefaults(
  defineProps<{
    subtasks: T[];
    projectKey: string;
    states?: ProjectState[];
    members?: ProjectMember[];
    labels?: ProjectLabel[];
    isMember?: boolean;
    // Adds an unlink button per row (used for blocker lists); emits `remove`.
    removable?: boolean;
    removingId?: string | null;
    strikeResolved?: boolean;
    // Picker mode: rows toggle a checkbox (emits `toggle`) and nothing links or edits.
    selectable?: boolean;
    selectedIds?: Set<string>;
  }>(),
  {
    states: () => [],
    members: () => [],
    labels: () => [],
    isMember: false,
    removable: false,
    removingId: null,
    strikeResolved: false,
    selectable: false,
    selectedIds: () => new Set<string>(),
  }
);

const emit = defineEmits<{ updated: []; remove: [subtask: T]; toggle: [id: string] }>();

defineSlots<{ note?: (props: { subtask: T }) => unknown }>();

function isResolved(subtask: Subtask) {
  return subtask.state_type === "completed" || subtask.state_type === "cancelled";
}

const { updateTask } = useTasks();
const updatingId = ref<string | null>(null);

const openSubtask = ref<Subtask | null>(null);
const sheetOpen = ref(false);

function openDetail(subtask: Subtask) {
  if (props.selectable) return;
  openSubtask.value = subtask;
  sheetOpen.value = true;
}

function isolateClick(event: Event) {
  if (props.selectable) return;
  event.stopPropagation();
  event.preventDefault();
}

// Inline state editing is only offered to members who have states to pick from.
// Rows from other projects have their own states, so they're read-only.
const canEditState = computed(() => !props.selectable && props.isMember && props.states.length > 0);

function isForeign(subtask: Subtask) {
  return subtask.project_key !== props.projectKey;
}

const openIsForeign = computed(() => !!openSubtask.value && isForeign(openSubtask.value));

async function changeState(subtask: Subtask, stateId: string) {
  if (stateId === subtask.state_id || updatingId.value) return;
  updatingId.value = subtask.id;
  const res = await updateTask(props.projectKey, subtask.task_number, { state_id: stateId });
  updatingId.value = null;
  if (res.success) emit("updated");
  else toast.error(res.error || "Failed to update state");
}

// Collect all people involved: creator + assignees (deduplicated), matching the
// main task list's "users" column.
function involvedPeople(subtask: Subtask) {
  const people: { id: string; firstName: string; lastName: string; avatarUrl?: string }[] = [];
  const seen = new Set<string>();

  if (subtask.created_by && !seen.has(subtask.created_by)) {
    seen.add(subtask.created_by);
    people.push({
      id: subtask.created_by,
      firstName: subtask.creator_first_name || "",
      lastName: subtask.creator_last_name || "",
      avatarUrl: subtask.creator_avatar_url,
    });
  }

  for (const a of subtask.assignees ?? []) {
    if (!seen.has(a.user_id)) {
      seen.add(a.user_id);
      people.push({
        id: a.user_id,
        firstName: a.first_name,
        lastName: a.last_name,
        avatarUrl: a.avatar_url,
      });
    }
  }

  return people;
}
</script>

<template>
  <div
    class="divide-y divide-border/50"
    :class="{ 'overflow-hidden rounded-lg border border-border/50': !selectable }"
  >
    <component
      :is="selectable ? 'label' : 'button'"
      v-for="subtask in subtasks"
      :key="subtask.id"
      :type="selectable ? undefined : 'button'"
      class="block w-full cursor-pointer text-left"
      @click="openDetail(subtask)"
    >
      <div
        class="subtask-row group grid items-center bg-background/50 px-3 py-2.5 transition-colors hover:bg-muted/50"
        :class="{ 'subtask-row--removable': removable, 'subtask-row--selectable': selectable }"
      >
        <Checkbox
          v-if="selectable"
          :model-value="selectedIds.has(subtask.id)"
          @update:model-value="emit('toggle', subtask.id)"
        />

        <!-- Col 1: Task ID (opens the full page) -->
        <span v-if="selectable" class="truncate px-2 font-mono text-sm text-muted-foreground">
          {{ subtask.task_id }}
        </span>
        <NuxtLink
          v-else
          :to="`/projects/${subtask.project_key}/tasks/${subtask.task_number}`"
          :title="`Open ${subtask.task_id}`"
          class="-my-2.5 flex w-fit items-center gap-1.5 rounded-md px-2 py-2.5 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          @click.stop
        >
          <Maximize2 class="size-3.5 shrink-0 opacity-50" />
          <span class="font-mono text-sm truncate">{{ subtask.task_id }}</span>
        </NuxtLink>

        <!-- Col 2: Title -->
        <div class="min-w-0">
          <span
            class="block truncate text-sm font-medium"
            :class="strikeResolved && isResolved(subtask) ? 'text-muted-foreground line-through' : ''"
          >
            {{ subtask.title }}
          </span>
          <slot name="note" :subtask="subtask" />
        </div>

        <!-- Col 3: State badge (editable for members) -->
        <div class="min-w-0 justify-self-end" @click="isolateClick">
          <TaskStateSelector
            v-if="canEditState && !isForeign(subtask)"
            :states="states"
            :model-value="subtask.state_id"
            :task="subtask"
            :disabled="updatingId === subtask.id"
            compact
            dense
            @update:model-value="(id: string) => changeState(subtask, id)"
          />
          <div
            v-else
            class="flex items-center gap-1 rounded-md border bg-muted/50 px-1.5 py-0.5 w-fit"
          >
            <span
              class="size-2.5 shrink-0 rounded-full"
              :style="{ backgroundColor: subtask.state_color }"
            />
            <span class="text-xs text-muted-foreground whitespace-nowrap">{{ subtask.state_name }}</span>
          </div>
        </div>

        <!-- Col 4: Stacked avatars -->
        <div class="items-center justify-end" :class="selectable ? 'hidden sm:flex' : 'flex'">
          <div v-if="involvedPeople(subtask).length > 0" class="flex -space-x-1.5">
            <component
              :is="selectable ? 'span' : NuxtLink"
              v-for="person in involvedPeople(subtask).slice(0, 4)"
              :key="person.id"
              :to="selectable ? undefined : `/profile/${person.id}`"
              :title="`${person.firstName} ${person.lastName}`"
              class="hover:z-10"
              @click="(e: Event) => !selectable && e.stopPropagation()"
            >
              <Avatar class="size-6 border-2 border-background transition-transform hover:scale-110">
                <AvatarImage
                  v-if="person.avatarUrl"
                  :src="person.avatarUrl"
                  :alt="`${person.firstName} ${person.lastName}`"
                />
                <AvatarFallback class="text-[10px]" :seed="person.id">
                  {{ person.firstName?.[0] || "" }}{{ person.lastName?.[0] || "" }}
                </AvatarFallback>
              </Avatar>
            </component>
            <Avatar
              v-if="involvedPeople(subtask).length > 4"
              class="size-6 border-2 border-background"
              :title="`${involvedPeople(subtask).length - 4} more`"
            >
              <AvatarFallback class="text-[10px] bg-muted">
                +{{ involvedPeople(subtask).length - 4 }}
              </AvatarFallback>
            </Avatar>
          </div>
        </div>

        <!-- Col 5 (optional): Unlink -->
        <div v-if="removable" class="flex justify-end" @click.stop.prevent>
          <Button
            variant="ghost"
            size="icon"
            class="size-6 text-muted-foreground hover:text-destructive"
            :aria-label="`Unlink ${subtask.task_id}`"
            :disabled="removingId === subtask.id"
            @click="emit('remove', subtask)"
          >
            <Loader2 v-if="removingId === subtask.id" class="size-3.5 animate-spin" />
            <X v-else class="size-3.5" />
          </Button>
        </div>
      </div>
    </component>

    <TaskDetailSheet
      v-if="!selectable"
      v-model:open="sheetOpen"
      :project-key="openSubtask?.project_key ?? projectKey"
      :task-number="openSubtask?.task_number ?? null"
      :title="openSubtask ? `${openSubtask.task_id}: ${openSubtask.title}` : undefined"
      :states="openIsForeign ? [] : states"
      :members="openIsForeign ? [] : members"
      :labels="openIsForeign ? [] : labels"
      :is-member="isMember && !openIsForeign"
      @updated="emit('updated')"
    />
  </div>
</template>

<style scoped>
.subtask-row {
  grid-template-columns: auto 1fr 10rem 5rem;
  column-gap: 0.375rem;
}

.subtask-row--removable {
  grid-template-columns: auto 1fr 10rem 5rem 1.5rem;
}

.subtask-row--selectable {
  grid-template-columns: auto auto 1fr auto;
}

@media (min-width: 640px) {
  .subtask-row--selectable {
    grid-template-columns: auto auto 1fr 10rem 5rem;
  }
}
</style>
