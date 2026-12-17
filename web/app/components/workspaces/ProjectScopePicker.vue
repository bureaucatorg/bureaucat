<script setup lang="ts">
import { Check, ChevronDown } from "lucide-vue-next";
import type { Project } from "~/types";

const props = defineProps<{ workspaceId: string; idPrefix: string }>();

const scope = defineModel<"all" | "only" | "except">("scope", { required: true });
const projectIds = defineModel<string[]>("projectIds", { required: true });

const { listWorkspaceProjects } = useWorkspaces();

const projects = ref<Project[]>([]);
const pickerOpen = ref(false);
const selectedProjects = computed(() => projects.value.filter((p) => projectIds.value.includes(p.id)));

onMounted(async () => {
  const result = await listWorkspaceProjects(props.workspaceId, 1, 100);
  if (result.success && result.data) projects.value = result.data.projects ?? [];
});

function toggleProject(id: string) {
  projectIds.value = projectIds.value.includes(id)
    ? projectIds.value.filter((p) => p !== id)
    : [...projectIds.value, id];
}
</script>

<template>
  <div class="space-y-2">
    <Label>Projects</Label>
    <RadioGroup v-model="scope" class="gap-2">
      <div class="flex items-center gap-2">
        <RadioGroupItem :id="`${idPrefix}-scope-all`" value="all" />
        <Label :for="`${idPrefix}-scope-all`" class="font-normal">All projects in this workspace</Label>
      </div>
      <div class="flex items-center gap-2">
        <RadioGroupItem :id="`${idPrefix}-scope-only`" value="only" />
        <Label :for="`${idPrefix}-scope-only`" class="font-normal">Only the projects I pick</Label>
      </div>
      <div class="flex items-center gap-2">
        <RadioGroupItem :id="`${idPrefix}-scope-except`" value="except" />
        <Label :for="`${idPrefix}-scope-except`" class="font-normal">All except the projects I pick</Label>
      </div>
    </RadioGroup>

    <Popover v-if="scope !== 'all'" v-model:open="pickerOpen">
      <PopoverTrigger as-child>
        <Button type="button" variant="outline" class="w-full justify-between font-normal">
          <span class="truncate">
            {{ selectedProjects.length ? selectedProjects.map((p) => p.project_key).join(", ") : "Pick projects" }}
          </span>
          <ChevronDown class="size-3.5 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" class="w-[var(--reka-popover-trigger-width)] p-0">
        <Command>
          <CommandInput placeholder="Search projects..." />
          <CommandList>
            <CommandEmpty>No project found.</CommandEmpty>
            <CommandGroup>
              <CommandItem
                v-for="p in projects"
                :key="p.id"
                :value="`${p.project_key} ${p.name}`"
                @select="toggleProject(p.id)"
              >
                <Check class="size-3.5" :class="projectIds.includes(p.id) ? 'opacity-100' : 'opacity-0'" />
                <span class="font-mono text-xs text-muted-foreground">{{ p.project_key }}</span>
                <span class="truncate">{{ p.name }}</span>
              </CommandItem>
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  </div>
</template>
