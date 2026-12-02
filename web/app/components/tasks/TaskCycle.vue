<script setup lang="ts">
import { ChevronDown, Loader2, Maximize2, Check } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { CycleSibling } from "~/types";

const props = withDefaults(
  defineProps<{
    projectKey: string;
    taskId: string;
    cycleId?: string;
    cycleTitle?: string;
    canEdit: boolean;
    dense?: boolean;
  }>(),
  { dense: false }
);

const emit = defineEmits<{
  refresh: [];
}>();

const { listSiblings, addTasksToCycle, removeTaskFromCycle } = useCycles();

const open = ref(false);
const cycles = ref<CycleSibling[]>([]);
const loadingCycles = ref(false);
const updating = ref(false);

const statusLabels: Record<string, string> = {
  active: "Active",
  upcoming: "Upcoming",
  completed: "Completed",
};

async function loadCycles() {
  loadingCycles.value = true;
  const result = await listSiblings(props.projectKey);
  if (result.success && result.data) {
    cycles.value = result.data;
  } else {
    toast.error(result.error || "Failed to load cycles");
  }
  loadingCycles.value = false;
}

watch(open, (isOpen) => {
  if (isOpen && !cycles.value.length) loadCycles();
});

async function selectCycle(cycle: CycleSibling) {
  if (cycle.id === props.cycleId) {
    open.value = false;
    return;
  }

  updating.value = true;
  // A task belongs to at most one cycle, so detach from the current one first.
  if (props.cycleId) {
    const removed = await removeTaskFromCycle(props.projectKey, props.cycleId, props.taskId);
    if (!removed.success) {
      updating.value = false;
      toast.error(removed.error || "Failed to update cycle");
      return;
    }
  }
  const result = await addTasksToCycle(props.projectKey, cycle.id, [props.taskId]);
  updating.value = false;
  open.value = false;

  if (result.success) {
    toast.success(`Added to ${cycle.title}`);
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to add task to cycle");
  }
}

async function clearCycle() {
  if (!props.cycleId) return;
  updating.value = true;
  const result = await removeTaskFromCycle(props.projectKey, props.cycleId, props.taskId);
  updating.value = false;
  open.value = false;

  if (result.success) {
    toast.success("Removed from cycle");
    emit("refresh");
  } else {
    toast.error(result.error || "Failed to remove task from cycle");
  }
}

function formatRange(cycle: CycleSibling): string {
  const fmt = (d: string) =>
    new Date(d).toLocaleDateString("en-US", { month: "short", day: "numeric" });
  return `${fmt(cycle.start_date)} – ${fmt(cycle.end_date)}`;
}
</script>

<template>
  <div class="flex items-center justify-between gap-2">
    <p class="shrink-0 text-xs text-muted-foreground">Cycle</p>

    <div class="flex min-w-0 items-center gap-1" :class="canEdit ? '' : dense ? 'pr-[30px]' : 'pr-8'">
      <NuxtLink
        v-if="canEdit && cycleId"
        :to="`/projects/${projectKey}/cycles/${cycleId}`"
        aria-label="Open cycle"
        title="Open cycle"
        class="shrink-0 text-muted-foreground transition-colors hover:text-foreground"
      >
        <Maximize2 class="size-3.5 opacity-50" />
      </NuxtLink>

      <Popover v-if="canEdit" v-model:open="open">
        <PopoverTrigger as-child>
          <Button
            variant="ghost"
            role="combobox"
            class="h-auto min-w-0 shrink gap-1.5 px-0 py-0 font-medium hover:bg-transparent has-[>svg]:pl-0"
            :class="[cycleId ? '' : 'text-muted-foreground', dense ? 'text-xs' : '']"
            :disabled="updating"
          >
            <Loader2 v-if="updating" class="size-3.5 animate-spin" />
            <span class="truncate" :title="cycleTitle">{{ cycleTitle || "None" }}</span>
            <ChevronDown class="shrink-0 opacity-50" :class="dense ? 'size-3' : 'size-3.5'" />
          </Button>
        </PopoverTrigger>
        <PopoverContent align="end" class="w-64 p-0">
          <div v-if="loadingCycles" class="flex items-center justify-center py-3">
            <Loader2 class="size-4 animate-spin text-muted-foreground" />
          </div>
          <Command v-else>
            <CommandInput placeholder="Search cycles..." />
            <CommandList>
              <p
                v-if="!cycles.length"
                class="px-2 py-3 text-center text-xs text-muted-foreground"
              >
                No cycles in this project
              </p>
              <CommandEmpty>No cycle found.</CommandEmpty>
              <CommandGroup>
                <CommandItem
                  v-for="cycle in cycles"
                  :key="cycle.id"
                  :value="`${cycle.title} ${cycle.id}`"
                  @select="selectCycle(cycle)"
                >
                  <Check
                    class="size-3.5"
                    :class="cycle.id === cycleId ? 'opacity-100' : 'opacity-0'"
                  />
                  <span class="min-w-0 flex-1">
                    <span class="block truncate">{{ cycle.title }}</span>
                    <span class="block text-xs text-muted-foreground">
                      {{ statusLabels[cycle.status] || cycle.status }} · {{ formatRange(cycle) }}
                    </span>
                  </span>
                  <NuxtLink
                    :to="`/projects/${projectKey}/cycles/${cycle.id}`"
                    :aria-label="`Open ${cycle.title}`"
                    title="Open cycle"
                    class="shrink-0 cursor-pointer text-muted-foreground transition-colors hover:text-foreground"
                    @click.stop="open = false"
                  >
                    <Maximize2 class="size-3.5 text-current opacity-50" />
                  </NuxtLink>
                </CommandItem>
              </CommandGroup>
              <template v-if="cycleId">
                <CommandSeparator />
                <CommandGroup>
                  <CommandItem
                    value="remove-from-cycle"
                    class="text-destructive data-[highlighted]:text-destructive"
                    @select="clearCycle"
                  >
                    Remove from cycle
                  </CommandItem>
                </CommandGroup>
              </template>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>

      <NuxtLink
        v-else-if="cycleId"
        :to="`/projects/${projectKey}/cycles/${cycleId}`"
        class="min-w-0 truncate font-medium hover:underline"
        :class="dense ? 'text-xs' : 'text-sm'"
        :title="cycleTitle"
      >
        {{ cycleTitle }}
      </NuxtLink>
      <span v-else class="text-muted-foreground" :class="dense ? 'text-xs' : 'text-sm'">None</span>
    </div>
  </div>
</template>
