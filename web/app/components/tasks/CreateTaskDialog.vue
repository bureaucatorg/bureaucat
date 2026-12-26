<script setup lang="ts">
import { Loader2, Check, ChevronsUpDown, Search } from "lucide-vue-next";
import { toast } from "vue-sonner";
import { ESTIMATE_MAX, parseEstimateInput } from "~/types";
import type {
  Project,
  ProjectState,
  ProjectLabel,
  ProjectMember,
  TaskTemplate,
  SubtaskCandidate,
} from "~/types";

const props = withDefaults(
  defineProps<{
    // Locked-project mode (e.g. opened from /projects/[key]): pass the key plus
    // its metadata and the project selector stays hidden.
    projectKey?: string;
    states?: ProjectState[];
    labels?: ProjectLabel[];
    members?: ProjectMember[];
    templates?: TaskTemplate[];
    // Selector mode (e.g. opened from /dashboard or Shift+C): the dialog fetches
    // the workspace-scoped project list itself and shows a project picker. It
    // also fetches the chosen project's metadata on selection.
    projectSelector?: boolean;
    // Selector mode only: a project key to pre-select when the dialog opens
    // (e.g. the current project when Shift+C is pressed on /projects/[key]).
    initialProjectKey?: string;
    // Selector mode only: when true, the project picker lists projects across
    // every workspace instead of only the active one (mirrors the dashboard's
    // "All workspaces" toggle).
    allWorkspaces?: boolean;
    // Subtask mode (opened from a parent task's detail page): the created task
    // becomes a child of this (project-local) parent number. The dialog stays on
    // the current page instead of navigating to the new task.
    parentTaskNumber?: number;
  }>(),
  {
    states: () => [],
    labels: () => [],
    members: () => [],
    templates: () => [],
  }
);

const open = defineModel<boolean>("open", { default: false });

const emit = defineEmits<{
  created: [];
}>();

const { getAuthHeader } = useAuth();
const { currentWorkspace } = useWorkspaces();
const { createTask, listSubtaskCandidates, attachSubtasks } = useTasks();
// Files picked in the description toolbar before the task exists; linked to it
// right after creation.
const {
  pending: pendingFiles,
  uploading: attachmentsUploading,
  addFiles: addPendingFiles,
  remove: removePendingFile,
  clear: clearPendingFiles,
  attachAll: attachPendingFiles,
} = usePendingAttachments();
const { listStates, listLabels, listMembers, listTemplates } = useProjects();

// --- Project selection ---
// Selector mode is active when the caller opts into the project picker; the
// dialog then owns fetching the (workspace-scoped) list of projects to choose
// from.
const selectable = computed(() => props.projectSelector === true);
const selectedProjectKey = ref("");
const showProjectPopover = ref(false);
const metaLoading = ref(false);

// The workspace-scoped project list for the picker, fetched on open. Kept
// local (not the shared useProjects store) so it never clobbers a caller's
// own project grid.
const availableProjects = ref<Project[]>([]);

async function fetchProjects() {
  try {
    let url = "/api/v1/projects?page=1&per_page=100";
    if (!props.allWorkspaces && currentWorkspace.value) {
      url += `&workspace_id=${currentWorkspace.value.id}`;
    }
    const res = await fetch(url, { headers: getAuthHeader() });
    if (res.ok) {
      const data = await res.json();
      availableProjects.value = data.projects || [];
    }
  } catch {
    // silently fail — the picker just shows no projects to choose from
  }
}

// Metadata fetched on-demand when a project is chosen (selector mode only).
const fetchedStates = ref<ProjectState[]>([]);
const fetchedLabels = ref<ProjectLabel[]>([]);
const fetchedMembers = ref<ProjectMember[]>([]);
const fetchedTemplates = ref<TaskTemplate[]>([]);

const effectiveProjectKey = computed(() =>
  selectable.value ? selectedProjectKey.value : props.projectKey ?? ""
);
const effStates = computed(() => (selectable.value ? fetchedStates.value : props.states));
const effLabels = computed(() => (selectable.value ? fetchedLabels.value : props.labels));
const effMembers = computed(() => (selectable.value ? fetchedMembers.value : props.members));
const effTemplates = computed(() =>
  selectable.value ? fetchedTemplates.value : props.templates
);

const selectedProject = computed(
  () => availableProjects.value.find((p) => p.project_key === selectedProjectKey.value) ?? null
);

function projectSearchText(p: Project) {
  return `${p.name} ${p.project_key}`;
}

const loading = ref(false);
const error = ref<string | null>(null);
const selectedTemplateId = ref("");
const form = ref({
  title: "",
  description: "",
  state_id: "",
  priority: 0,
  estimate: "" as string | number,
  start_date: undefined as string | undefined,
  due_date: undefined as string | undefined,
  assignees: [] as string[],
  labels: [] as string[],
});

const { workflows, getWorkflow } = useWorkflow();
watch(
  effectiveProjectKey,
  (key) => {
    if (key) getWorkflow(key);
  },
  { immediate: true }
);
// With the workflow engine on, new tasks may only start in entry states.
const startStates = computed(() => {
  const entry = entryStateIds(workflows[effectiveProjectKey.value]);
  return entry ? effStates.value.filter((s) => entry.has(s.id)) : effStates.value;
});
const defaultState = computed(
  () => startStates.value.find((s) => s.is_default) ?? (startStates.value === effStates.value ? undefined : startStates.value[0])
);
watch(startStates, (list) => {
  if (form.value.state_id && !list.some((s) => s.id === form.value.state_id)) {
    form.value.state_id = defaultState.value?.id || "";
  }
});

// Shares its key with the /tasks/new page so one unfinished task draft follows
// the user between the two. Empty until a project is chosen (persistence off),
// and subtask composers get their own scope. Restored on open rather than on
// mount, since the dialog resets its form there.
const draftScope = computed(() => {
  const key = effectiveProjectKey.value;
  if (!key) return "";
  return props.parentTaskNumber != null
    ? `task-new:${key}:sub:${props.parentTaskNumber}`
    : `task-new:${key}`;
});
const titleDraft = useDraft(
  computed(() => (draftScope.value ? `${draftScope.value}:title` : "")),
  computed({
    get: () => form.value.title,
    set: (v) => {
      form.value.title = v;
    },
  }),
  { autoRestore: false }
);
const descriptionDraft = useDraft(
  computed(() => (draftScope.value ? `${draftScope.value}:description` : "")),
  computed({
    get: () => form.value.description,
    set: (v) => {
      form.value.description = v;
    },
  }),
  { autoRestore: false }
);

function resetForm() {
  form.value = {
    title: "",
    description: "",
    state_id: defaultState.value?.id || "",
    priority: 0,
    estimate: "",
    start_date: undefined,
    due_date: undefined,
    assignees: [],
    labels: [],
  };
  selectedTemplateId.value = "";
  error.value = null;
  clearPendingFiles();
}

async function loadProjectMeta(key: string) {
  metaLoading.value = true;
  const [s, l, m, t] = await Promise.all([
    listStates(key),
    listLabels(key),
    listMembers(key),
    listTemplates(key),
  ]);
  fetchedStates.value = s.data ?? [];
  fetchedLabels.value = l.data ?? [];
  fetchedMembers.value = m.data ?? [];
  fetchedTemplates.value = t.data ?? [];
  metaLoading.value = false;
  // Reset project-dependent fields now that metadata is available.
  form.value.state_id = defaultState.value?.id || "";
  form.value.assignees = [];
  form.value.labels = [];
  selectedTemplateId.value = "";
}

// True while a project is being pre-selected on open, so the dialog's default
// auto-focus can be redirected to the Template field.
const focusTemplateOnOpen = ref(false);

// Controls the Template popover so it can be auto-opened after a project is
// chosen.
const templateOpen = ref(false);

const titleInput = ref<{ $el: HTMLInputElement } | null>(null);
let stopMetaWait: (() => void) | null = null;

// Opening an empty picker would only cover the Title field, so jump to Title then.
function openTemplateOrFocusTitle() {
  // rAF (after nextTick) lets reka-ui's dialog/popover focus management settle
  // first; otherwise the dropdown opens and is immediately closed as focus is
  // reclaimed by the dialog/popover.
  nextTick(() => {
    requestAnimationFrame(() => {
      if (effTemplates.value.length > 0 || templateMissing.value) templateOpen.value = true;
      else titleInput.value?.$el.focus();
    });
  });
}

function focusTemplateField() {
  stopMetaWait?.();
  stopMetaWait = null;
  const ready = () => !!selectedProjectKey.value && !metaLoading.value;
  if (ready()) return openTemplateOrFocusTitle();
  stopMetaWait = watch(ready, (ok) => {
    if (!ok) return;
    stopMetaWait?.();
    stopMetaWait = null;
    openTemplateOrFocusTitle();
  });
}

// Redirect the dialog's initial focus to the Template field when a project is
// already chosen; otherwise keep reka-ui's default focus handling.
function handleOpenAutoFocus(event: Event) {
  if (!focusTemplateOnOpen.value) return;
  event.preventDefault();
  focusTemplateOnOpen.value = false;
  focusTemplateField();
}

// Set when a project is picked from the popover, so its close-auto-focus lands
// on the Template field instead of returning focus to the project trigger.
const focusTemplateOnPopoverClose = ref(false);

function handleProjectCloseAutoFocus(event: Event) {
  if (!focusTemplateOnPopoverClose.value) return;
  event.preventDefault();
  focusTemplateOnPopoverClose.value = false;
  focusTemplateField();
}

async function selectProject(key: string) {
  selectedProjectKey.value = key;
  // Closing the popover would normally return focus to the project trigger;
  // redirect it to the Template field instead (see handleProjectCloseAutoFocus).
  focusTemplateOnPopoverClose.value = showProjectPopover.value;
  showProjectPopover.value = false;
  await loadProjectMeta(key);
}

const {
  selectedTemplate,
  templateFields,
  hasFields,
  fieldValues,
  fieldErrors,
  validate: validateTemplateFields,
  payload: templatePayload,
} = useTemplateForm({
  selectedTemplateId,
  templates: effTemplates,
  labels: effLabels,
  members: effMembers,
  form,
});

// Locked-project mode is only used for subtasks, which never need a template.
const requireTemplate = computed(() => !!selectedProject.value?.require_template);
const templateMissing = computed(
  () => requireTemplate.value && !isSubtaskMode.value && !selectedTemplateId.value
);

watch(open, async (isOpen) => {
  if (isOpen) {
    if (selectable.value) {
      // Set synchronously, before any await, so the dialog's open-auto-focus
      // (which fires on mount) sees the intent to focus the Template field when
      // a project will be pre-selected. Corrected below if it isn't found.
      focusTemplateOnOpen.value = !!props.initialProjectKey;
      selectedProjectKey.value = "";
      fetchedStates.value = [];
      fetchedLabels.value = [];
      fetchedMembers.value = [];
      fetchedTemplates.value = [];
      await fetchProjects();
      // If the caller supplied a project (e.g. Shift+C on /projects/[key]) and
      // it's in the fetched list, pre-select it and skip the picker. Otherwise
      // drop the cursor straight into the project picker so the user can start
      // typing to search immediately. Deferred so it happens after the dialog's
      // own open/focus handling has settled.
      const preselect =
        props.initialProjectKey &&
        availableProjects.value.some((p) => p.project_key === props.initialProjectKey)
          ? props.initialProjectKey
          : "";
      // No project to pre-select after all — let the dialog focus normally.
      if (!preselect) focusTemplateOnOpen.value = false;
      nextTick(() => {
        if (preselect) {
          selectProject(preselect);
        } else {
          showProjectPopover.value = true;
        }
      });
    }
    resetForm();
    titleDraft.restore();
    descriptionDraft.restore();
  } else {
    stopMetaWait?.();
    stopMetaWait = null;
  }
});

async function handleSubmit() {
  if (!effectiveProjectKey.value) {
    error.value = "Please select a project";
    return;
  }
  const { start_date, due_date } = form.value;
  if (start_date && due_date && new Date(start_date) > new Date(due_date)) {
    error.value = "Start date cannot be after due date";
    return;
  }
  if (templateMissing.value) {
    error.value = "This project requires a template";
    return;
  }
  const estimate = parseEstimateInput(form.value.estimate);
  if (estimate === undefined) {
    error.value = `Estimate must be a whole number between 0 and ${ESTIMATE_MAX}`;
    return;
  }
  if (!validateTemplateFields()) {
    error.value = "Fill in the required template fields";
    return;
  }

  loading.value = true;
  error.value = null;

  const result = await createTask(effectiveProjectKey.value, {
    title: form.value.title,
    description: form.value.description || undefined,
    state_id: form.value.state_id || undefined,
    priority: form.value.priority,
    estimate: estimate ?? undefined,
    start_date,
    due_date,
    assignees: form.value.assignees.length > 0 ? form.value.assignees : undefined,
    labels: form.value.labels.length > 0 ? form.value.labels : undefined,
    parent_task_number: props.parentTaskNumber,
    ...templatePayload(),
  });

  if (result.success && result.data) {
    await attachPendingFiles(result.data.project_key, result.data.task_number);
  }

  loading.value = false;

  if (result.success && result.data) {
    titleDraft.clear();
    descriptionDraft.clear();
    open.value = false;
    emit("created");
    // Subtask mode stays on the parent's page; standalone create navigates to
    // the new task.
    if (props.parentTaskNumber != null) {
      toast.success(`Subtask ${result.data.task_id} created`);
    } else {
      toast.success(`Task ${result.data.task_id} created`);
      await navigateTo(
        `/projects/${result.data.project_key}/tasks/${result.data.task_number}`
      );
    }
  } else {
    error.value = result.error || "Failed to create task";
  }
}

const isSubtaskMode = computed(() => props.parentTaskNumber != null);

// --- Subtask mode: "New" vs "Existing" (attach an existing task) ---
const subtaskTab = ref<"new" | "existing">("new");
const pickerSearch = ref("");
const candidates = ref<SubtaskCandidate[]>([]);
const candidatesLoading = ref(false);
const selectedIds = ref<Set<string>>(new Set());
const attaching = ref(false);
let pickerDebounce: ReturnType<typeof setTimeout> | null = null;

async function loadCandidates() {
  if (!isSubtaskMode.value || !props.projectKey || props.parentTaskNumber == null) return;
  candidatesLoading.value = true;
  const result = await listSubtaskCandidates(
    props.projectKey,
    props.parentTaskNumber,
    pickerSearch.value,
    100
  );
  candidatesLoading.value = false;
  candidates.value = result.success ? result.data ?? [] : [];
}

function toggleCandidate(id: string) {
  if (selectedIds.value.has(id)) selectedIds.value.delete(id);
  else selectedIds.value.add(id);
  selectedIds.value = new Set(selectedIds.value);
}

// Load candidates when the user first switches to the Existing tab.
watch(subtaskTab, (tab) => {
  if (tab === "existing" && candidates.value.length === 0 && !candidatesLoading.value) {
    loadCandidates();
  }
});

watch(pickerSearch, () => {
  if (pickerDebounce) clearTimeout(pickerDebounce);
  pickerDebounce = setTimeout(loadCandidates, 250);
});

// Reset the picker whenever the dialog opens in subtask mode.
watch(open, (isOpen) => {
  if (isOpen && isSubtaskMode.value) {
    subtaskTab.value = "new";
    pickerSearch.value = "";
    candidates.value = [];
    selectedIds.value = new Set();
  }
});

async function handleAttach() {
  if (selectedIds.value.size === 0 || props.parentTaskNumber == null || !props.projectKey) return;
  attaching.value = true;
  error.value = null;
  const ids = Array.from(selectedIds.value);
  const result = await attachSubtasks(props.projectKey, props.parentTaskNumber, ids);
  attaching.value = false;
  if (result.success) {
    open.value = false;
    emit("created");
    toast.success(`Added ${ids.length} subtask${ids.length === 1 ? "" : "s"}`);
  } else {
    error.value = result.error || "Failed to attach subtasks";
  }
}

const priorities = [
  { value: 0, label: "No priority" },
  { value: 1, label: "Low" },
  { value: 2, label: "Medium" },
  { value: 3, label: "High" },
  { value: 4, label: "Urgent" },
];

function selectTemplate(id: string) {
  selectedTemplateId.value = id;
  templateOpen.value = false;
}

// shadcn/reka-ui Select works with string values only, so this adapter bridges
// to the form's numeric priority.
const priorityValue = computed({
  get: () => String(form.value.priority),
  set: (v: string) => {
    form.value.priority = Number(v);
  },
});

const selectedAssignees = computed(() =>
  effMembers.value.filter((m) => form.value.assignees.includes(m.user_id))
);

// Members not yet picked — the pool offered in the assignee popover.
const availableAssignees = computed(() => {
  const selected = new Set(form.value.assignees);
  return effMembers.value.filter((m) => !m.deactivated && !selected.has(m.user_id));
});

const selectedLabels = computed(() =>
  effLabels.value.filter((l) => form.value.labels.includes(l.id))
);

// Labels not yet picked — the pool offered in the label popover.
const availableLabels = computed(() => {
  const selected = new Set(form.value.labels);
  return effLabels.value.filter((l) => !selected.has(l.id));
});

function memberSearchText(m: ProjectMember) {
  return `${m.first_name} ${m.last_name} ${m.username}`;
}

function addAssignee(userId: string) {
  if (!form.value.assignees.includes(userId)) {
    form.value.assignees.push(userId);
  }
}

function removeAssignee(userId: string) {
  form.value.assignees = form.value.assignees.filter((id) => id !== userId);
}

function addLabel(labelId: string) {
  if (!form.value.labels.includes(labelId)) {
    form.value.labels.push(labelId);
  }
}

function removeLabel(labelId: string) {
  form.value.labels = form.value.labels.filter((id) => id !== labelId);
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent
      class="sm:max-w-4xl max-h-[85vh] overflow-y-auto"
      @open-auto-focus="handleOpenAutoFocus"
    >
      <DialogHeader>
        <DialogTitle>{{ isSubtaskMode ? "Add Subtask" : "Create New Task" }}</DialogTitle>
        <DialogDescription>
          <template v-if="isSubtaskMode">
            Create a new subtask under {{ projectKey }}-{{ parentTaskNumber }}, or attach an existing task from any project in this workspace.
          </template>
          <template v-else-if="selectable">
            {{ selectedProject ? `Add a new task to ${selectedProject.name}` : "Select a project to add a task to" }}
          </template>
          <template v-else>
            Add a new task to {{ projectKey }}
          </template>
        </DialogDescription>
      </DialogHeader>

      <!-- Subtask mode: choose between creating a new task or attaching one. -->
      <Tabs v-if="isSubtaskMode" v-model="subtaskTab" class="w-full">
        <TabsList class="grid w-full grid-cols-2">
          <TabsTrigger value="new">New</TabsTrigger>
          <TabsTrigger value="existing">Existing</TabsTrigger>
        </TabsList>
      </Tabs>

      <!-- Attach-existing picker (subtask mode, Existing tab). -->
      <div v-if="isSubtaskMode && subtaskTab === 'existing'" class="space-y-3">
        <div
          v-if="error"
          class="rounded-md bg-destructive/10 p-3 text-sm text-destructive"
        >
          {{ error }}
        </div>

        <div class="relative">
          <Search class="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input v-model="pickerSearch" placeholder="Search by title or task ID..." class="pl-9" />
        </div>

        <div class="overflow-hidden rounded-md border">
          <div
            class="grid items-center gap-3 border-b bg-muted/40 px-3 py-2 text-[10px] font-semibold uppercase tracking-wider text-muted-foreground"
            style="grid-template-columns: 20px 90px minmax(0, 1fr);"
          >
            <span></span>
            <span>Task ID</span>
            <span>Title</span>
          </div>
          <div class="max-h-96 overflow-y-auto [scrollbar-gutter:stable]">
            <div
              v-if="candidatesLoading"
              class="flex items-center justify-center py-10 text-sm text-muted-foreground"
            >
              <Loader2 class="mr-2 size-4 animate-spin" /> Loading…
            </div>
            <div
              v-else-if="candidates.length === 0"
              class="py-10 text-center text-sm text-muted-foreground"
            >
              No eligible tasks found.
            </div>
            <label
              v-for="task in candidates"
              v-else
              :key="task.id"
              class="grid cursor-pointer items-center gap-3 border-b border-border/40 px-3 py-2 last:border-0 hover:bg-muted/40"
              style="grid-template-columns: 20px 90px minmax(0, 1fr);"
            >
              <Checkbox
                :model-value="selectedIds.has(task.id)"
                @update:model-value="toggleCandidate(task.id)"
              />
              <span class="shrink-0 font-mono text-[11px] text-muted-foreground">
                {{ task.task_id }}
              </span>
              <span class="min-w-0">
                <span class="block truncate text-sm">{{ task.title }}</span>
                <span
                  v-if="task.parent_task_id"
                  class="block truncate text-[11px] text-amber-600 dark:text-amber-400"
                  :title="`Attaching moves it here from ${task.parent_task_id}`"
                >
                  already subtask of {{ task.parent_task_id }} {{ task.parent_title }}
                </span>
                <span
                  v-else-if="task.parent_hidden"
                  class="block truncate text-[11px] text-amber-600 dark:text-amber-400"
                >
                  already subtask of a task in a project you can't access
                </span>
              </span>
            </label>
          </div>
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" :disabled="attaching" @click="open = false">
            Cancel
          </Button>
          <Button :disabled="attaching || selectedIds.size === 0" @click="handleAttach">
            <Loader2 v-if="attaching" class="mr-2 size-4 animate-spin" />
            Attach {{ selectedIds.size || "" }} task{{ selectedIds.size === 1 ? "" : "s" }}
          </Button>
        </DialogFooter>
      </div>

      <form
        v-show="!isSubtaskMode || subtaskTab === 'new'"
        class="space-y-4"
        @submit.prevent="handleSubmit"
      >
        <div
          v-if="error"
          class="rounded-md bg-destructive/10 p-3 text-sm text-destructive"
        >
          {{ error }}
        </div>

        <!-- Project selector (selector mode only) -->
        <div v-if="selectable" class="space-y-2">
          <Label>Project</Label>
          <SearchableSelect
            v-model:open="showProjectPopover"
            :items="availableProjects"
            :get-search-text="projectSearchText"
            :get-key="(p) => p.id"
            placeholder="Search projects..."
            empty-text="No projects found"
            content-class="w-[var(--reka-popover-trigger-width)]"
            @select="(p) => selectProject(p.project_key)"
            @close-auto-focus="handleProjectCloseAutoFocus"
          >
            <template #trigger>
              <Button
                type="button"
                variant="outline"
                role="combobox"
                :disabled="loading"
                class="w-full justify-between font-normal"
              >
                <span class="flex min-w-0 items-center gap-2">
                  <template v-if="selectedProject">
                    <span class="truncate">{{ selectedProject.name }}</span>
                    <span class="shrink-0 rounded bg-muted px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                      {{ selectedProject.project_key }}
                    </span>
                  </template>
                  <span v-else class="text-muted-foreground">Select a project...</span>
                </span>
                <ChevronsUpDown class="size-4 shrink-0 opacity-50" />
              </Button>
            </template>
            <template #option="{ item: project }">
              <Check
                class="size-3.5 shrink-0 text-primary"
                :class="selectedProjectKey === project.project_key ? 'opacity-100' : 'opacity-0'"
              />
              <span class="min-w-0 flex-1 truncate">{{ project.name }}</span>
              <span class="shrink-0 rounded bg-muted px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                {{ project.project_key }}
              </span>
            </template>
          </SearchableSelect>
        </div>

        <!-- Loading project metadata -->
        <div v-if="metaLoading" class="flex items-center gap-2 py-2 text-sm text-muted-foreground">
          <Loader2 class="size-4 animate-spin" />
          Loading project details...
        </div>

        <!-- All fields are always shown; project-dependent fields (state,
             assignees, labels, templates) simply populate once a project is
             chosen in selector mode. -->
        <div class="space-y-2">
          <Label for="template">
            Template
            <span v-if="requireTemplate && !isSubtaskMode" class="text-destructive" aria-hidden="true">*</span>
          </Label>
            <Popover v-model:open="templateOpen">
              <PopoverTrigger as-child>
                <Button
                  id="template"
                  type="button"
                  variant="outline"
                  role="combobox"
                  :disabled="loading"
                  class="w-full justify-between font-normal"
                >
                  <span v-if="selectedTemplate" class="truncate">{{ selectedTemplate.name }}</span>
                  <span v-else class="text-muted-foreground">{{ templateMissing ? "Select a template" : "No template" }}</span>
                  <ChevronsUpDown class="size-4 shrink-0 opacity-50" />
                </Button>
              </PopoverTrigger>
              <PopoverContent align="start" class="w-[var(--reka-popover-trigger-width)] p-0">
                <Command>
                  <CommandInput placeholder="Search templates..." />
                  <CommandList>
                    <CommandEmpty>No template found.</CommandEmpty>
                    <CommandGroup>
                      <CommandItem v-if="!requireTemplate || isSubtaskMode" value="no-template" @select="selectTemplate('')">
                        <Check :class="['size-4', selectedTemplateId ? 'opacity-0' : 'opacity-100']" />
                        No template
                      </CommandItem>
                      <CommandItem
                        v-for="tmpl in effTemplates"
                        :key="tmpl.id"
                        :value="`${tmpl.name} ${tmpl.id}`"
                        @select="selectTemplate(tmpl.id)"
                      >
                        <Check :class="['size-4', selectedTemplateId === tmpl.id ? 'opacity-100' : 'opacity-0']" />
                        <span class="truncate">{{ tmpl.name }}</span>
                      </CommandItem>
                    </CommandGroup>
                  </CommandList>
                </Command>
              </PopoverContent>
            </Popover>
          </div>

          <div class="space-y-2">
            <Label for="title">Title</Label>
            <Input
              id="title"
              ref="titleInput"
              v-model="form.title"
              placeholder="Task title"
              required
              :disabled="loading"
            />
          </div>

          <TemplateFieldsForm
            v-if="hasFields"
            v-model="fieldValues"
            :fields="templateFields"
            :errors="fieldErrors"
            :guidance="selectedTemplate?.description"
            :disabled="loading"
          />

          <div class="space-y-2">
            <Label>{{ hasFields ? "Additional details (optional)" : "Description" }}</Label>
            <TiptapEditor
              v-model="form.description"
              :disabled="loading"
              :uploading="attachmentsUploading"
              :members="effMembers"
              @files-dropped="addPendingFiles"
            />
            <PendingAttachmentList
              :files="pendingFiles"
              :disabled="loading"
              @remove="removePendingFile"
            />
          </div>

          <div class="grid grid-cols-2 gap-4 sm:grid-cols-3">
            <div class="space-y-2">
              <Label for="state">State</Label>
              <Select v-model="form.state_id" :disabled="loading">
                <SelectTrigger id="state" class="w-full">
                  <SelectValue placeholder="Select a state" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="state in startStates" :key="state.id" :value="state.id">
                    {{ state.name }}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div class="space-y-2">
              <Label for="priority">Priority</Label>
              <Select v-model="priorityValue" :disabled="loading">
                <SelectTrigger id="priority" class="w-full">
                  <SelectValue placeholder="Select priority" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="p in priorities" :key="p.value" :value="String(p.value)">
                    {{ p.label }}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div class="space-y-2">
              <Label for="estimate">Estimate</Label>
              <Input
                id="estimate"
                v-model="form.estimate"
                inputmode="numeric"
                placeholder="Not estimated"
                class="tabular-nums"
                :disabled="loading"
              />
            </div>
          </div>

          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div class="space-y-2">
              <Label for="start_date">Start date</Label>
              <DateTimePicker
                id="start_date"
                v-model="form.start_date"
                :max="form.due_date"
                :disabled="loading"
              />
            </div>
            <div class="space-y-2">
              <Label for="due_date">Due date</Label>
              <DateTimePicker
                id="due_date"
                v-model="form.due_date"
                :min="form.start_date"
                default-time="17:00"
                :disabled="loading"
              />
            </div>
          </div>

          <div class="space-y-2">
            <Label>Assignees</Label>
            <TokenSelect
              :selected="selectedAssignees"
              :available="availableAssignees"
              :get-key="(m) => m.user_id"
              :get-search-text="memberSearchText"
              :disabled="loading"
              placeholder="Add assignees..."
              empty-text="No members found"
              @add="(m) => addAssignee(m.user_id)"
              @remove="(m) => removeAssignee(m.user_id)"
            >
              <template #chip="{ item: member }">
                <Avatar class="size-5">
                  <AvatarFallback class="text-[10px]" :seed="member.user_id">
                    {{ member.first_name[0] }}{{ member.last_name[0] }}
                  </AvatarFallback>
                </Avatar>
                <span class="truncate">{{ member.first_name }} {{ member.last_name }}</span>
              </template>
              <template #option="{ item: member }">
                <Avatar class="size-6">
                  <AvatarFallback class="text-xs" :seed="member.user_id">
                    {{ member.first_name[0] }}{{ member.last_name[0] }}
                  </AvatarFallback>
                </Avatar>
                {{ member.first_name }} {{ member.last_name }}
              </template>
            </TokenSelect>
          </div>

          <div class="space-y-2">
            <Label>Labels</Label>
            <TokenSelect
              :selected="selectedLabels"
              :available="availableLabels"
              :get-key="(l) => l.id"
              :get-search-text="(l) => l.name"
              :chip-style="(l) => ({ backgroundColor: l.color + '20', color: l.color })"
              :chip-class="() => 'pl-2 pr-1 font-medium'"
              :disabled="loading"
              placeholder="Add labels..."
              empty-text="No labels found"
              @add="(l) => addLabel(l.id)"
              @remove="(l) => removeLabel(l.id)"
            >
              <template #chip="{ item: label }">
                <span class="truncate">{{ label.name }}</span>
              </template>
              <template #option="{ item: label }">
                <div
                  class="size-3 shrink-0 rounded-full"
                  :style="{ backgroundColor: label.color }"
                />
                {{ label.name }}
              </template>
            </TokenSelect>
          </div>

        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            :disabled="loading"
            @click="open = false"
          >
            Cancel
          </Button>
          <Button type="submit" :disabled="loading || !form.title || !effectiveProjectKey || templateMissing">
            <Loader2 v-if="loading" class="mr-2 size-4 animate-spin" />
            {{ isSubtaskMode ? "Create Subtask" : "Create Task" }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
