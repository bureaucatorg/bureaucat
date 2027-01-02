<script setup lang="ts">
import {
  ChevronDown,
  Loader2,
  Pencil,
  Plus,
  Trash2,
  FolderInput,
  Lock,
  MoreHorizontal,
  Network,
  Check,
  X,
  Calendar as CalendarIcon,
  Clock,
  Copy,
  Link,
  Paperclip,
  Circle,
  CircleDot,
  CheckCircle2,
  XCircle,
} from "lucide-vue-next";
import { createReusableTemplate } from "@vueuse/core";
import type { ComponentPublicInstance } from "vue";
import { toast } from "vue-sonner";
import { marked } from "marked";
import { CalendarDate, type DateValue } from "@internationalized/date";
import type {
  ActivityLogEntry,
  Comment,
  Project,
  ProjectLabel,
  ProjectMember,
  ProjectState,
  Task,
  UpdateTaskRequest,
} from "~/types";
import { PRIORITY_LABELS } from "~/types";
import { mdToHtml, renderRichText } from "~/utils/markdown";
import { textBeforeClick } from "~/utils/clickToEdit";
import { isHtmlEmpty } from "~/utils/trimHtml";

const renderer = new marked.Renderer();
renderer.link = ({ href, title, text }) => {
  const titleAttr = title ? ` title="${title}"` : "";
  return `<a href="${href}"${titleAttr} target="_blank" rel="noopener noreferrer">${text}</a>`;
};
marked.setOptions({ breaks: true, gfm: true, renderer });

const props = withDefaults(
  defineProps<{
    projectKey: string;
    taskNum: number;
    // Null while loading, or when the task is only viewable here; the task is then read-only.
    project: Project | null;
    projectStates?: ProjectState[];
    members?: ProjectMember[];
    projectLabels?: ProjectLabel[];
    inPanel?: boolean;
  }>(),
  { projectStates: () => [], members: () => [], projectLabels: () => [], inPanel: false }
);

const emit = defineEmits<{
  loaded: [task: Task];
  updated: [];
  deleted: [];
  moved: [payload: { targetKey: string; newTaskNumber?: number }];
}>();

const { projectKey, taskNum } = toRefs(props);

// Task, comments and activity are local: a task page and the task panel can be open together.
const currentTask = ref<Task | null>(null);
const comments = ref<Comment[]>([]);
const commentsLoading = ref(false);
const activities = ref<ActivityLogEntry[]>([]);
const activitiesLoading = ref(false);

const {
  getTask,
  updateTask: patchTask,
  deleteTask,
  listSubtasks,
  detachSubtask,
  listBlockers,
  listBlockerCandidates,
  addBlockers,
  removeBlocker,
} = useTasks();
const { listComments } = useComments();
const { listActivity } = useActivity();
const { listAttachments, attachFile, deleteAttachment } = useAttachments();
const { uploadFiles, uploading: descriptionUploading } = useFileAttach();

const states = computed<ProjectState[]>(() => {
  const task = currentTask.value;
  if (props.projectStates.length || !task) return props.projectStates;
  return [{ id: task.state_id, name: task.state_name, color: task.state_color, state_type: task.state_type } as ProjectState];
});

watch(currentTask, (task) => task && emit("loaded", task));

const loading = ref(true);
const error = ref<string | null>(null);
const isMissing = computed(() => /not found/i.test(error.value || ""));
const showMoreFields = ref(false);
// The "page" container only exists outside the panel, so the panel always stacks the fields.
const FIELD_GROUP = "*:py-2 @2xl/page:divide-y @2xl/page:divide-border @2xl/page:*:py-3";
const editingTitle = ref(false);
const editingDescription = ref(false);
const editTitle = ref("");
const editDescription = ref("");
const initialDescription = ref("");
const {
  fields: answerFields,
  values: answerValues,
  errors: answerErrors,
  start: startAnswers,
  changes: answerChanges,
  validate: validateAnswers,
} = useTaskAnswersForm(currentTask);
const [DefineTitle, ReuseTitle] = createReusableTemplate<{ task: Task }>();
const titleInput = ref<ComponentPublicInstance | null>(null);
const savingTitle = ref(false);
const updating = ref(false);
const deleting = ref(false);
const showDeleteConfirm = ref(false);

const { user } = useAuth();
const isAdmin = computed(() => props.project?.role === "admin");
// The personal graph only has workspaces you belong to; global admins can open tasks outside them.
const graphLink = computed(() => {
  const taskId = `${projectKey.value}-${taskNum.value}`;
  return {
    path: user.value?.user_type === "admin" ? "/admin/graph" : "/graph",
    query: { focus: taskId, task: taskId },
  };
});
// A disabled project is read-only, so write affordances are suppressed even for
// members. The backend enforces this too.
const isDisabled = computed(() => props.project?.disabled ?? false);
const isMember = computed(
  () =>
    !isDisabled.value &&
    (props.project?.role === "admin" || props.project?.role === "member")
);
const isCreator = computed(() => user.value?.id === currentTask.value?.created_by);
const canDelete = computed(() => !!props.project && !isDisabled.value && (isAdmin.value || isCreator.value));

const currentPriority = computed(() => {
  const p = currentTask.value?.priority ?? 0;
  return PRIORITY_LABELS[p] || PRIORITY_LABELS[0];
});

const currentState = computed(() =>
  states.value.find((s) => s.id === currentTask.value?.state_id)
);

const stateIconMap: Record<string, typeof Circle> = {
  backlog: Clock,
  unstarted: Circle,
  started: CircleDot,
  completed: CheckCircle2,
  cancelled: XCircle,
};

async function loadActivity() {
  activitiesLoading.value = true;
  const result = await listActivity(projectKey.value, taskNum.value);
  if (result.success && result.data) activities.value = result.data;
  activitiesLoading.value = false;
}

async function loadComments() {
  commentsLoading.value = true;
  const result = await listComments(projectKey.value, taskNum.value);
  if (result.success && result.data) comments.value = result.data;
  commentsLoading.value = false;
}

async function updateTask(data: UpdateTaskRequest) {
  const result = await patchTask(projectKey.value, taskNum.value, data);
  if (result.success && result.data) {
    currentTask.value = result.data;
    emit("updated");
  }
  return result;
}

async function loadData(silent = false) {
  if (silent && (loading.value || error.value)) return;
  loading.value = !silent;
  error.value = null;

  const taskResult = await getTask(projectKey.value, taskNum.value);
  if (!taskResult.success || !taskResult.data) {
    error.value = taskResult.error || "Task not found";
    loading.value = false;
    return;
  }
  currentTask.value = taskResult.data;

  await Promise.all([
    loadComments(),
    loadActivity(),
    loadTaskAttachments(),
    loadSubtasks(),
    loadBlockers(),
  ]);

  loading.value = false;
}

async function focusTitle(caret: number) {
  await nextTick();
  const input = titleInput.value?.$el as HTMLTextAreaElement | undefined;
  input?.focus();
  input?.setSelectionRange(caret, caret);
}

function startEditTitle(caret?: number) {
  if (!isMember.value) return;
  editTitle.value = currentTask.value?.title || "";
  editingTitle.value = true;
  focusTitle(caret ?? editTitle.value.length);
}

function handleTitleClick(event: MouseEvent) {
  const before = textBeforeClick(event);
  if (before !== null) startEditTitle(before.length);
}

function cancelEditTitle() {
  editingTitle.value = false;
  editTitle.value = "";
}

function handleTitleBlur() {
  // Switching tabs or windows also blurs the input; keep editing in that case.
  if (document.hasFocus()) saveTitle();
}

function handleTitleEnter(event: KeyboardEvent) {
  if (event.isComposing) return;
  event.preventDefault();
  saveTitle();
}

async function saveTitle() {
  if (!editingTitle.value || savingTitle.value) return;
  const title = editTitle.value.trim().replace(/\s*\n\s*/g, " ");
  const current = currentTask.value?.title || "";
  if (!title || title === current) {
    if (!title && current.trim()) toast.error("Title can't be empty");
    cancelEditTitle();
    return;
  }

  savingTitle.value = true;
  const result = await updateTask({ title });
  savingTitle.value = false;

  if (result.success) {
    toast.success("Title updated");
    cancelEditTitle();
  } else {
    toast.error(result.error || "Failed to update title");
    focusTitle(editTitle.value.length);
  }
}

function startEditDescription() {
  const desc = currentTask.value?.description || "";
  // Convert markdown to HTML for the editor (handles legacy markdown descriptions)
  editDescription.value = desc.startsWith("<") ? desc : (marked(desc) as string);
  initialDescription.value = editDescription.value;
  startAnswers();
  editingDescription.value = true;
}

function handleEditorReady(html: string) {
  initialDescription.value = html;
  editDescription.value = html;
}

function cancelEditDescription() {
  editingDescription.value = false;
  editDescription.value = "";
}

function handleDescriptionEscape(event: KeyboardEvent) {
  if (!event.defaultPrevented && editDescription.value === initialDescription.value && !answerChanges()) {
    cancelEditDescription();
  }
}

async function saveDescription() {
  if (updating.value) return;
  const isEmpty = isHtmlEmpty(editDescription.value);
  const unchanged =
    editDescription.value === initialDescription.value ||
    (isEmpty && !currentTask.value?.description);
  const fields = answerChanges();
  if (unchanged && !fields) {
    cancelEditDescription();
    return;
  }
  if (fields && !validateAnswers()) {
    toast.error("Fix the highlighted fields");
    return;
  }

  updating.value = true;
  const result = await updateTask({
    description: unchanged ? undefined : isEmpty ? "" : editDescription.value,
    fields,
  });
  updating.value = false;

  if (result.success) {
    toast.success("Description updated");
    cancelEditDescription();
  } else {
    toast.error(result.error || "Failed to update description");
  }
}

async function handleStateChange(stateId: string) {
  updating.value = true;
  const result = await updateTask({
    state_id: stateId,
  });
  updating.value = false;

  if (result.success) {
    toast.success("State updated");
    await loadActivity();
  } else {
    toast.error(result.error || "Failed to update state");
  }
}

async function handlePriorityChange(priority: number) {
  updating.value = true;
  const result = await updateTask({
    priority,
  });
  updating.value = false;

  if (result.success) {
    toast.success("Priority updated");
    await loadActivity();
  } else {
    toast.error(result.error || "Failed to update priority");
  }
}

async function handleEstimateChange(estimate: number | null) {
  updating.value = true;
  const result = await updateTask({ estimate });
  updating.value = false;

  if (result.success) {
    toast.success(estimate == null ? "Estimate cleared" : "Estimate updated");
    await loadActivity();
  } else {
    toast.error(result.error || "Failed to update estimate");
  }
}

const startDateOpen = ref(false);
const dueDateOpen = ref(false);
const startDateDraft = ref<DateValue | undefined>();
const startTimeDraft = ref("09:00");
const dueDateDraft = ref<DateValue | undefined>();
const dueTimeDraft = ref("17:00");

function isoToCalendarDate(iso: string | undefined): DateValue | undefined {
  if (!iso) return undefined;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return undefined;
  return new CalendarDate(d.getFullYear(), d.getMonth() + 1, d.getDate());
}

function isoToTimeInput(iso: string | undefined, fallback: string): string {
  if (!iso) return fallback;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return fallback;
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

function combineDateTime(date: DateValue, time: string): string {
  const [hh, mm] = time.split(":").map((n) => parseInt(n, 10));
  const d = new Date(date.year, date.month - 1, date.day, hh || 0, mm || 0, 0, 0);
  return d.toISOString();
}

function formatDateTime(iso: string): string {
  return new Date(iso).toLocaleString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
}

watch(startDateOpen, (open) => {
  if (!open) return;
  startDateDraft.value = isoToCalendarDate(currentTask.value?.start_date);
  startTimeDraft.value = isoToTimeInput(currentTask.value?.start_date, "09:00");
});

watch(dueDateOpen, (open) => {
  if (!open) return;
  dueDateDraft.value = isoToCalendarDate(currentTask.value?.due_date);
  dueTimeDraft.value = isoToTimeInput(currentTask.value?.due_date, "17:00");
});

async function updateDate(field: "start_date" | "due_date", value: string | null) {
  updating.value = true;
  const result = await updateTask({
    [field]: value,
  });
  updating.value = false;

  const label = field === "start_date" ? "Start date" : "Due date";
  if (result.success) {
    toast.success(value === null ? `${label} cleared` : `${label} updated`);
    await loadActivity();
  } else {
    toast.error(result.error || `Failed to update ${label.toLowerCase()}`);
  }
}

const startMaxValue = computed(() => isoToCalendarDate(currentTask.value?.due_date));
const dueMinValue = computed(() => isoToCalendarDate(currentTask.value?.start_date));

async function saveStartDate() {
  if (!startDateDraft.value) return;
  const iso = combineDateTime(startDateDraft.value, startTimeDraft.value);
  const due = currentTask.value?.due_date;
  if (due && new Date(iso) > new Date(due)) {
    toast.error("Start date cannot be after due date");
    return;
  }
  startDateOpen.value = false;
  await updateDate("start_date", iso);
}

async function saveDueDate() {
  if (!dueDateDraft.value) return;
  const iso = combineDateTime(dueDateDraft.value, dueTimeDraft.value);
  const start = currentTask.value?.start_date;
  if (start && new Date(iso) < new Date(start)) {
    toast.error("Due date cannot be before start date");
    return;
  }
  dueDateOpen.value = false;
  await updateDate("due_date", iso);
}

async function clearStartDate() {
  startDateOpen.value = false;
  await updateDate("start_date", null);
}

async function clearDueDate() {
  dueDateOpen.value = false;
  await updateDate("due_date", null);
}

async function handleDelete() {
  deleting.value = true;
  const result = await deleteTask(projectKey.value, taskNum.value);
  deleting.value = false;

  if (result.success) {
    toast.success("Task deleted");
    showDeleteConfirm.value = false;
    emit("deleted");
  } else {
    toast.error(result.error || "Failed to delete task");
  }
}

const showMoveDialog = ref(false);

// Subtasks
const subtasks = ref<import("~/types").Subtask[]>([]);
const subtasksHidden = ref(0);
const subtasksLoading = ref(false);
const showCreateSubtask = ref(false);
// A subtask cannot itself have subtasks (one level of nesting).
const isSubtask = computed(
  () => currentTask.value?.parent_task_id != null || !!currentTask.value?.parent_hidden
);
const parentKey = computed(() => currentTask.value?.parent_project_key ?? projectKey.value);
// Subtasks move with a parent in the same project; ones with a parent elsewhere move on their own.
const movesWithParent = computed(
  () => currentTask.value?.parent_task_id != null && parentKey.value === projectKey.value
);
const canMove = computed(() => isMember.value && !movesWithParent.value);

async function loadSubtasks() {
  subtasksLoading.value = loading.value;
  const result = await listSubtasks(projectKey.value, taskNum.value);
  if (result.success && result.data) {
    subtasks.value = result.data;
    subtasksHidden.value = result.hidden ?? 0;
  }
  subtasksLoading.value = false;
}

const detachingSubtaskId = ref<string | null>(null);

async function handleDetachSubtask(subtask: import("~/types").Subtask) {
  detachingSubtaskId.value = subtask.id;
  const result = await detachSubtask(projectKey.value, taskNum.value, subtask.id);
  detachingSubtaskId.value = null;
  if (result.success) {
    toast.success(`Detached ${subtask.task_id}`);
    await Promise.all([loadSubtasks(), refreshTask()]);
  } else {
    toast.error(result.error || "Failed to detach subtask");
  }
}

async function onSubtaskUpdated() {
  await loadSubtasks();
  emit("updated");
}

async function onSubtaskCreated() {
  await Promise.all([loadSubtasks(), refreshTask()]);
}

// Blockers (links in both directions, across the workspace's projects)
const blockedBy = ref<import("~/types").Subtask[]>([]);
const blocking = ref<import("~/types").Subtask[]>([]);
const blockedByHidden = ref(0);
const blockingHidden = ref(0);
const blockersLoading = ref(false);
const removingBlockerId = ref<string | null>(null);
const showBlockerPicker = ref(false);
const blockerRelation = ref<import("~/types").BlockerRelation>("blocked_by");

const blockerSections = computed(() => [
  { relation: "blocked_by" as const, label: "Blocked by", tasks: blockedBy.value, hidden: blockedByHidden.value, empty: "Nothing is blocking this task." },
  { relation: "blocking" as const, label: "Blocking", tasks: blocking.value, hidden: blockingHidden.value, empty: "This task isn't blocking anything." },
]);

const blockerPickerCopy = computed(() =>
  blockerRelation.value === "blocked_by"
    ? { title: "Add blockers", description: "Pick tasks from any project in this workspace that block this one, or create a new one here." }
    : { title: "Add blocked tasks", description: "Pick tasks from any project in this workspace that this one blocks, or create a new one here." }
);

async function loadBlockers() {
  blockersLoading.value = loading.value;
  const result = await listBlockers(projectKey.value, taskNum.value);
  if (result.success && result.data) {
    blockedBy.value = result.data.blocked_by;
    blocking.value = result.data.blocking;
    blockedByHidden.value = result.data.blocked_by_hidden;
    blockingHidden.value = result.data.blocking_hidden;
  }
  blockersLoading.value = false;
}

function openBlockerPicker(relation: import("~/types").BlockerRelation) {
  blockerRelation.value = relation;
  showBlockerPicker.value = true;
}

function loadBlockerCandidates(search: string, limit: number) {
  return listBlockerCandidates(projectKey.value, taskNum.value, search, limit);
}

function addSelectedBlockers(taskIds: string[]) {
  return addBlockers(projectKey.value, taskNum.value, taskIds, blockerRelation.value);
}

async function onBlockersChanged() {
  await Promise.all([loadBlockers(), loadActivity()]);
  emit("updated");
}

async function handleRemoveBlocker(task: import("~/types").Subtask) {
  removingBlockerId.value = task.id;
  const result = await removeBlocker(projectKey.value, taskNum.value, task.id);
  removingBlockerId.value = null;
  if (result.success) {
    toast.success(`Unlinked ${task.task_id}`);
    await onBlockersChanged();
  } else {
    toast.error(result.error || "Failed to remove blocker");
  }
}

function handleTaskMoved(payload: { targetKey: string; newTaskNumber?: number }) {
  toast.success("Task moved");
  emit("moved", payload);
}

async function refreshTask() {
  const [result] = await Promise.all([getTask(projectKey.value, taskNum.value), loadActivity()]);
  if (result.success && result.data) currentTask.value = result.data;
  emit("updated");
}

async function refreshComments() {
  await loadComments();
  await loadActivity();
  emit("updated");
}

const renderedDescription = computed(() => {
  const answers = currentTask.value?.template?.html;
  const desc = currentTask.value?.description;
  if (!answers) return renderRichText(desc);
  const extra = mdToHtml(desc);
  return renderRichText(isHtmlEmpty(extra) ? answers : `${answers}<h3>Additional details</h3>${extra}`);
});
const hasDescription = computed(() => !isHtmlEmpty(renderedDescription.value));

function formatDate(dateStr: string): string {
  return new Date(dateStr).toLocaleDateString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
}

// Task attachments
const taskAttachments = ref<import("~/composables/useAttachments").Attachment[]>([]);
const taskAttachmentsLoading = ref(false);

async function loadTaskAttachments() {
  taskAttachmentsLoading.value = loading.value;
  const result = await listAttachments(projectKey.value, taskNum.value, "task");
  if (result.success && result.data) {
    taskAttachments.value = result.data;
  }
  taskAttachmentsLoading.value = false;
}

async function handleDescriptionFilesDropped(files: File[]) {
  const results = await uploadFiles(files);
  for (const r of results) {
    const result = await attachFile(projectKey.value, taskNum.value, "task", r.uploadId);
    if (result.success && result.data) {
      taskAttachments.value.push(result.data);
    }
  }
  if (results.length > 0) {
    toast.success(`${results.length} file${results.length > 1 ? "s" : ""} attached`);
  }
}

async function handleDeleteTaskAttachment(attachmentId: string) {
  const result = await deleteAttachment(projectKey.value, taskNum.value, "task", attachmentId);
  if (result.success) {
    taskAttachments.value = taskAttachments.value.filter((a) => a.id !== attachmentId);
  }
}

const copiedLink = ref(false);
const copiedId = ref(false);
async function copyTaskId() {
  try {
    await navigator.clipboard.writeText(`${projectKey.value}-${taskNum.value}`);
    copiedId.value = true;
    toast.success("Task ID copied");
    setTimeout(() => (copiedId.value = false), 2000);
  } catch {
    toast.error("Failed to copy task ID");
  }
}

function copyLink() {
  navigator.clipboard.writeText(`${window.location.origin}/projects/${projectKey.value}/tasks/${taskNum.value}`);
  copiedLink.value = true;
  toast.success("Link copied");
  setTimeout(() => { copiedLink.value = false; }, 2000);
}

onMounted(() => {
  loadData();
});
onDataChanged(() => loadData(true));
const { revision } = useTaskPanel();
watch(revision, () => loadData(true));
</script>

<template>
  <div :class="inPanel ? '@container' : '@container/page'">
    <DefineTitle v-slot="{ task }">
      <div :class="inPanel && 'max-h-32 overflow-y-auto'">
        <Textarea
          v-if="editingTitle"
          ref="titleInput"
          v-model="editTitle"
          aria-label="Title"
          rows="1"
          class="block min-h-0 resize-none rounded-none border-0 bg-transparent p-0 text-2xl font-bold shadow-none focus-visible:ring-0 md:text-2xl dark:bg-transparent"
          :disabled="savingTitle"
          @keydown.enter="handleTitleEnter"
          @keydown.escape="cancelEditTitle"
          @blur="handleTitleBlur"
        />
        <h1
          v-else
          class="w-fit max-w-full break-words text-2xl font-bold"
          :class="[
            isMember && 'cursor-text rounded-md transition-colors hover:bg-muted/50',
            !task.title.trim() && 'italic text-muted-foreground',
          ]"
          :tabindex="isMember ? 0 : undefined"
          @click="handleTitleClick"
          @keydown.enter.prevent="startEditTitle()"
        >{{ task.title.trim() ? task.title : "Untitled task" }}</h1>
      </div>
      <div class="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
        <div v-if="currentState" class="hidden @2xl/page:flex items-center gap-1 rounded-md border bg-muted/50 px-1.5 py-0.5 w-fit">
          <component
            :is="stateIconMap[currentState.state_type] || Circle"
            class="size-3.5 stroke-[2.5]"
            :style="{ color: schemeColor(currentState.color) }"
          />
          <span>{{ currentState.name }}</span>
        </div>
        <div class="hidden @2xl/page:flex items-center gap-1 rounded-md border bg-muted/50 px-1.5 py-0.5 w-fit">
          <span
            class="size-2.5 rounded-full ring-1.5 ring-offset-1 ring-offset-background"
            :style="{ backgroundColor: schemeColor(currentPriority.color), '--tw-ring-color': schemeColor(currentPriority.color) }"
          />
          <span>{{ currentPriority.label }}</span>
        </div>
        <NuxtLink :to="`/profile/${task.created_by}`" class="flex items-center gap-1 rounded-md border bg-muted/50 py-0.5 pl-0.5 pr-1.5 w-fit hover:bg-muted transition-colors">
          <Avatar class="size-4">
            <AvatarImage v-if="task.creator_avatar_url" :src="task.creator_avatar_url" />
            <AvatarFallback class="text-[10px]" :seed="task.created_by">
              {{ task.creator_first_name?.[0] }}{{ task.creator_last_name?.[0] }}
            </AvatarFallback>
          </Avatar>
          <span>{{ task.creator_first_name }} {{ task.creator_last_name }}</span>
        </NuxtLink>
        <span>created on {{ formatDate(task.created_at) }}</span>
        <span class="@2xl/page:hidden">· updated on {{ formatDate(task.updated_at) }}</span>
      </div>
    </DefineTitle>

    <!-- Loading -->
    <div v-if="loading" class="flex items-center justify-center py-20">
      <Loader2 class="size-8 animate-spin text-muted-foreground" />
    </div>

    <!-- Error -->
    <NotFoundState
      v-else-if="error"
      :code="isMissing ? 404 : '!'"
      :title="isMissing ? 'Task not found' : 'Could not open this task'"
      :message="isMissing
        ? 'No task with this number exists in the project — it may have been deleted or moved elsewhere.'
        : error"
      :reference="`${projectKey}-${taskNum}`"
      :stamp="isMissing ? 'NOT ON FILE' : 'RETURNED'"
    >
      <template #actions>
        <Button as-child>
          <NuxtLink :to="`/projects/${projectKey}`">Back to project</NuxtLink>
        </Button>
        <Button variant="outline" @click="loadData()">Try again</Button>
      </template>
    </NotFoundState>

    <!-- Task content -->
    <template v-else-if="currentTask">
      <div :class="inPanel && 'sticky top-0 z-20 -mx-5 border-b bg-background px-5 pt-5 pb-4'">
        <!-- Breadcrumb -->
        <nav class="mb-6 flex items-center gap-2 text-sm text-muted-foreground">
          <NuxtLink to="/projects" class="hover:text-foreground">
            Projects
          </NuxtLink>
          <span>/</span>
          <NuxtLink
            :to="`/projects/${projectKey}`"
            class="font-semibold text-amber-600 hover:text-amber-700 dark:text-amber-500 dark:hover:text-amber-400"
          >
            {{ projectKey }}
          </NuxtLink>
          <span>/</span>
          <template v-if="currentTask.parent_task_number != null">
            <NuxtLink
              :to="`/projects/${parentKey}/tasks/${currentTask.parent_task_number}`"
              class="max-w-[16rem] truncate font-semibold text-amber-600 hover:text-amber-700 dark:text-amber-500 dark:hover:text-amber-400"
              :title="currentTask.parent_task_title"
            >
              {{ movesWithParent ? currentTask.parent_task_number : `${parentKey}-${currentTask.parent_task_number}` }}
            </NuxtLink>
            <span>/</span>
          </template>
          <NuxtLink
            :to="`/projects/${projectKey}/tasks/${taskNum}`"
            class="font-semibold text-amber-600 hover:text-amber-700 dark:text-amber-500 dark:hover:text-amber-400"
          >
            {{ taskNum }}
          </NuxtLink>
          <button
            type="button"
            :aria-label="`Copy ${projectKey}-${taskNum}`"
            :title="`Copy ${projectKey}-${taskNum}`"
            class="ml-1 rounded-md p-1 text-muted-foreground/50 hover:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
            @click="copyTaskId"
          >
            <Check v-if="copiedId" class="size-3.5 text-emerald-500" />
            <Copy v-else class="size-3.5" />
          </button>
          <button
            aria-label="Copy link"
            title="Copy link"
            class="-ml-1 rounded-md p-1 text-muted-foreground/50 hover:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
            @click="copyLink"
          >
            <Check v-if="copiedLink" class="size-3.5 text-emerald-500" />
            <Link v-else class="size-3.5" />
          </button>
          <NuxtLink
            :to="graphLink"
            aria-label="Show linked tasks on the graph"
            title="Show linked tasks on the graph"
            class="-ml-1 rounded-md p-1 text-muted-foreground/50 hover:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
          >
            <Network class="size-3.5" />
          </NuxtLink>
          <DropdownMenu v-if="canMove || canDelete">
            <DropdownMenuTrigger as-child>
              <Button
                variant="ghost"
                size="icon"
                class="ml-auto size-7 @2xl/page:hidden"
                aria-label="Task actions"
                title="Task actions"
              >
                <MoreHorizontal class="size-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem v-if="canMove" @select="showMoveDialog = true">
                <FolderInput class="size-3.5" />
                Move to project
              </DropdownMenuItem>
              <DropdownMenuItem v-if="canDelete" variant="destructive" @select="showDeleteConfirm = true">
                <Trash2 class="size-3.5" />
                Delete task
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </nav>

        <div
          v-if="isDisabled"
          class="mb-6 flex items-center gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm text-amber-700 dark:text-amber-400"
        >
          <Lock class="size-4 shrink-0" />
          <span>
            This project is disabled and read-only. No changes can be made until an admin re-enables it in Settings.
          </span>
        </div>

        <ReuseTitle v-if="inPanel" :task="currentTask" />
      </div>

      <div
        class="flex flex-col gap-6 @2xl/page:grid @2xl/page:grid-cols-[minmax(0,1fr)_16rem] @2xl/page:grid-rows-[auto_1fr] @2xl/page:gap-x-8"
      >
        <!-- Title -->
        <div v-if="!inPanel" class="min-w-0">
          <ReuseTitle :task="currentTask" />
        </div>

        <!-- Sidebar -->
        <div
          class="min-w-0 border-border py-2 @2xl/page:sticky @2xl/page:top-24 @2xl/page:col-start-2 @2xl/page:row-span-2 @2xl/page:row-start-1 @2xl/page:self-start @2xl/page:border-y-0 @2xl/page:border-l @2xl/page:py-0 @2xl/page:pl-8"
          :class="inPanel ? 'border-b' : 'border-y'"
        >
          <div class="grid gap-x-8 @lg:grid-cols-2 @2xl/page:grid-cols-1">
            <div class="min-w-0" :class="FIELD_GROUP">
              <!-- State -->
              <div>
                <div class="flex items-center justify-between">
                  <p class="text-xs text-muted-foreground">State</p>
                  <TaskStateSelector
                    :states="states"
                    :model-value="currentTask.state_id"
                    :task="currentTask"
                    :disabled="!isMember || updating"
                    compact
                    @update:model-value="handleStateChange"
                  />
                </div>
                <TaskNextSteps
                  v-if="projectStates.length"
                  :task="currentTask"
                  :states="states"
                  :members="members"
                  :activities="activities"
                  :can-edit="isMember"
                  :disabled="updating"
                  @move="handleStateChange"
                />
              </div>

              <!-- Priority -->
              <div class="flex items-center justify-between">
                <p class="text-xs text-muted-foreground">Priority</p>
                <TaskPrioritySelector
                  :model-value="currentTask.priority ?? 0"
                  :disabled="!isMember || updating"
                  @update:model-value="handlePriorityChange"
                />
              </div>

              <!-- Estimate -->
              <div class="flex items-center justify-between">
                <p class="text-xs text-muted-foreground">Estimate</p>
                <TaskEstimateSelector
                  :model-value="currentTask.estimate"
                  :disabled="!isMember || updating"
                  @update:model-value="handleEstimateChange"
                />
              </div>

              <!-- Cycle -->
              <div>
                <TaskCycle
                  :project-key="projectKey"
                  :task-id="currentTask.id"
                  :cycle-id="currentTask.cycle_id"
                  :cycle-title="currentTask.cycle_title"
                  :can-edit="isMember"
                  @refresh="refreshTask"
                />
              </div>

              <!-- Modules -->
              <div>
                <TaskModules
                  :project-key="projectKey"
                  :task-id="currentTask.id"
                  :modules="currentTask.modules || []"
                  :can-edit="isMember"
                  @refresh="refreshTask"
                />
              </div>

              <!-- Start date -->
              <div
                class="flex items-center justify-between gap-2"
                :class="currentTask.start_date && '@2xl/page:block @2xl/page:space-y-1'"
              >
                <p class="text-xs text-muted-foreground">Start date</p>
                <Popover v-model:open="startDateOpen">
                  <PopoverTrigger as-child>
                    <Button
                      variant="ghost"
                      class="h-auto gap-1.5 px-0 py-0 font-medium hover:bg-transparent has-[>svg]:pl-0"
                      :class="[
                        currentTask.start_date ? '@2xl/page:w-full @2xl/page:justify-start' : '',
                        !currentTask.start_date ? 'text-muted-foreground' : '',
                      ]"
                      :disabled="!isMember || updating"
                    >
                      <CalendarIcon class="size-3.5 opacity-70" />
                      <span>{{ currentTask.start_date ? formatDateTime(currentTask.start_date) : "Set date" }}</span>
                      <ChevronDown class="ml-auto size-3.5 text-muted-foreground opacity-50" />
                    </Button>
                  </PopoverTrigger>
                  <PopoverContent class="w-auto p-0" align="end">
                    <Calendar
                      v-model="startDateDraft"
                      layout="month-and-year"
                      :max-value="startMaxValue"
                    />
                    <div class="flex items-center gap-2 border-t px-3 py-2">
                      <CalendarIcon class="size-3.5 text-muted-foreground" />
                      <Input
                        v-model="startTimeDraft"
                        type="time"
                        class="h-8 flex-1 text-sm"
                      />
                      <Button
                        size="sm"
                        :disabled="!startDateDraft || updating"
                        @click="saveStartDate"
                      >
                        Save
                      </Button>
                    </div>
                    <div v-if="currentTask.start_date" class="border-t px-3 py-2">
                      <Button
                        variant="ghost"
                        size="sm"
                        class="w-full"
                        :disabled="updating"
                        @click="clearStartDate"
                      >
                        <X class="mr-1.5 size-3.5" />
                        Clear
                      </Button>
                    </div>
                  </PopoverContent>
                </Popover>
              </div>

              <!-- Due date -->
              <div
                class="flex items-center justify-between gap-2"
                :class="currentTask.due_date && '@2xl/page:block @2xl/page:space-y-1'"
              >
                <p class="text-xs text-muted-foreground">Due date</p>
                <Popover v-model:open="dueDateOpen">
                  <PopoverTrigger as-child>
                    <Button
                      variant="ghost"
                      class="h-auto gap-1.5 px-0 py-0 font-medium hover:bg-transparent has-[>svg]:pl-0"
                      :class="[
                        currentTask.due_date ? '@2xl/page:w-full @2xl/page:justify-start' : '',
                        !currentTask.due_date ? 'text-muted-foreground' : '',
                      ]"
                      :disabled="!isMember || updating"
                    >
                      <CalendarIcon class="size-3.5 opacity-70" />
                      <span>{{ currentTask.due_date ? formatDateTime(currentTask.due_date) : "Set date" }}</span>
                      <ChevronDown class="ml-auto size-3.5 text-muted-foreground opacity-50" />
                    </Button>
                  </PopoverTrigger>
                  <PopoverContent class="w-auto p-0" align="end">
                    <Calendar
                      v-model="dueDateDraft"
                      layout="month-and-year"
                      :min-value="dueMinValue"
                    />
                    <div class="flex items-center gap-2 border-t px-3 py-2">
                      <CalendarIcon class="size-3.5 text-muted-foreground" />
                      <Input
                        v-model="dueTimeDraft"
                        type="time"
                        class="h-8 flex-1 text-sm"
                      />
                      <Button
                        size="sm"
                        :disabled="!dueDateDraft || updating"
                        @click="saveDueDate"
                      >
                        Save
                      </Button>
                    </div>
                    <div v-if="currentTask.due_date" class="border-t px-3 py-2">
                      <Button
                        variant="ghost"
                        size="sm"
                        class="w-full"
                        :disabled="updating"
                        @click="clearDueDate"
                      >
                        <X class="mr-1.5 size-3.5" />
                        Clear
                      </Button>
                    </div>
                  </PopoverContent>
                </Popover>
              </div>
            </div>

            <div class="min-w-0 @2xl/page:border-t @2xl/page:border-border">
              <div :class="FIELD_GROUP">
                <!-- Assignees -->
                <div>
                  <TaskAssignees
                    :assignees="currentTask.assignees || []"
                    :project-key="projectKey"
                    :task-num="taskNum"
                    :members="members"
                    :is-member="isMember"
                    @refresh="refreshTask"
                  />
                </div>
              </div>
              <Button
                variant="ghost"
                size="sm"
                class="-ml-2 h-7 gap-1 px-2 text-xs text-muted-foreground @lg:hidden"
                :aria-expanded="showMoreFields"
                @click="showMoreFields = !showMoreFields"
              >
                {{ showMoreFields ? "Show less" : "Followers, labels and links" }}
                <ChevronDown class="size-3.5 transition-transform" :class="showMoreFields && 'rotate-180'" />
              </Button>
              <div
                class="@2xl/page:border-t @2xl/page:border-border"
                :class="[FIELD_GROUP, !showMoreFields && 'hidden @lg:block']"
              >
                <!-- Followers -->
                <div>
                  <TaskFollowers
                    :followers="currentTask.followers || []"
                    :project-key="projectKey"
                    :task-num="taskNum"
                    @refresh="refreshTask"
                  />
                </div>

                <!-- Labels -->
                <div>
                  <TaskLabels
                    :task-labels="currentTask.labels || []"
                    :project-key="projectKey"
                    :task-num="taskNum"
                    :project-labels="projectLabels"
                    :is-member="isMember"
                    @refresh="refreshTask"
                  />
                </div>

                <!-- Pull requests (linked by task key); renders nothing without a forge connection -->
                <TaskPullRequests
                  :project-key="projectKey"
                  :task-num="taskNum"
                  :can-edit="isMember"
                  @changed="refreshTask"
                />

                <!-- Manual links -->
                <div>
                  <TaskLinks
                    :project-key="projectKey"
                    :task-num="taskNum"
                    :can-edit="isMember"
                    @changed="refreshTask"
                  />
                </div>

                <!-- Created By -->
                <div class="hidden @2xl/page:block">
                  <p class="mb-2 text-xs text-muted-foreground">Created by</p>
                  <NuxtLink :to="`/profile/${currentTask.created_by}`" class="flex items-center gap-1.5 rounded-md border bg-muted/50 py-1 pl-1 pr-2.5 w-fit hover:bg-muted transition-colors">
                    <Avatar class="size-6">
                      <AvatarImage v-if="currentTask.creator_avatar_url" :src="currentTask.creator_avatar_url" />
                      <AvatarFallback class="text-xs" :seed="currentTask.created_by">
                        {{ currentTask.creator_first_name?.[0] }}{{ currentTask.creator_last_name?.[0] }}
                      </AvatarFallback>
                    </Avatar>
                    <span class="text-sm">
                      {{ currentTask.creator_first_name }} {{ currentTask.creator_last_name }}
                    </span>
                  </NuxtLink>
                </div>

                <!-- Dates -->
                <div class="hidden space-y-1.5 text-xs @2xl/page:block text-muted-foreground">
                  <div class="flex items-center gap-2">
                    <CalendarIcon class="size-3.5" />
                    <span>Created {{ formatDate(currentTask.created_at) }}</span>
                  </div>
                  <div class="flex items-center gap-2">
                    <Clock class="size-3.5" />
                    <span>Updated {{ formatDate(currentTask.updated_at) }}</span>
                  </div>
              </div>
                </div>
            </div>
          </div>

          <!-- Move (not offered when the task moves with its parent) -->
          <div v-if="canMove" class="mt-2 hidden @2xl/page:block border-t border-border pt-3">
            <Button
              variant="ghost"
              size="sm"
              class="w-full justify-start gap-2"
              @click="showMoveDialog = true"
            >
              <FolderInput class="size-3.5" />
              Move to project
            </Button>
          </div>

          <!-- Delete -->
          <div v-if="canDelete" class="mt-2 hidden @2xl/page:block border-t border-border pt-3">
            <Button
              variant="ghost"
              size="sm"
              class="w-full justify-start gap-2 text-destructive hover:bg-destructive/10 hover:text-destructive"
              @click="showDeleteConfirm = true"
            >
              <Trash2 class="size-3.5" />
              Delete task
            </Button>
          </div>
        </div>

        <!-- Main content -->
        <div class="min-w-0 space-y-6 @2xl/page:col-start-1">
          <!-- Description -->
          <div class="group">
            <div class="mb-2 flex items-center justify-between gap-2">
              <h2 class="text-sm font-medium text-muted-foreground">
                Description
              </h2>
              <Button
                v-if="isMember && !editingDescription && hasDescription"
                variant="ghost"
                size="icon"
                aria-label="Edit description"
                class="size-6 opacity-0 transition-opacity group-hover:opacity-100 focus:opacity-100 pointer-coarse:opacity-100"
                @click="startEditDescription()"
              >
                <Pencil class="size-3.5" />
              </Button>
            </div>
            <div
              v-if="editingDescription"
              class="space-y-2"
              @keydown.escape="handleDescriptionEscape"
              @keydown.ctrl.enter.capture.prevent.stop="saveDescription"
              @keydown.meta.enter.capture.prevent.stop="saveDescription"
            >
              <template v-if="answerFields.length">
                <TemplateFieldsForm
                  v-model="answerValues"
                  :fields="answerFields"
                  :errors="answerErrors"
                  :members="members"
                  :guidance="currentTask?.template?.guidance"
                  :disabled="updating"
                />
                <Label class="pt-2">Additional details (optional)</Label>
              </template>
              <TiptapEditor
                v-model="editDescription"
                :autofocus="!answerFields.length"
                @ready="handleEditorReady"
                :disabled="updating"
                :uploading="descriptionUploading"
                :members="members"
                @files-dropped="handleDescriptionFilesDropped"
              />
              <div class="flex gap-2">
                <Button size="sm" :disabled="updating" @click="saveDescription">
                  <Loader2 v-if="updating" class="mr-1.5 size-3 animate-spin" />
                  <Check v-else class="mr-1.5 size-3" />
                  Save
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  :disabled="updating"
                  @click="cancelEditDescription"
                >
                  <X class="mr-1.5 size-3" />
                  Cancel
                </Button>
              </div>
            </div>
            <div v-else>
              <div v-if="hasDescription">
                <div
                  class="prose prose-sm max-w-none dark:prose-invert"
                  v-html="renderedDescription"
                />
              </div>
              <button
                v-else-if="isMember"
                type="button"
                class="w-full rounded-lg border border-dashed p-4 text-left text-sm text-muted-foreground hover:border-solid hover:bg-muted/50"
                @click="startEditDescription()"
              >
                Add a description...
              </button>
              <p v-else class="text-sm italic text-muted-foreground">
                No description
              </p>
            </div>

            <!-- Task attachments -->
            <FileDropZone
              v-if="isMember"
              :uploading="descriptionUploading"
              accept="*/*"
              @files-dropped="handleDescriptionFilesDropped"
            >
              <AttachmentList
                :attachments="taskAttachments"
                :can-delete="isMember"
                :loading="taskAttachmentsLoading"
                @delete="handleDeleteTaskAttachment"
              />
              <!-- Without attachments the list renders nothing, leaving no
                   drop target — so offer one. -->
              <template #button="{ openFilePicker }">
                <button
                  v-if="!taskAttachments.length && !taskAttachmentsLoading"
                  type="button"
                  class="mt-2 flex w-full items-center justify-center gap-2 rounded-lg border border-dashed p-3 text-sm text-muted-foreground transition-colors hover:border-solid hover:bg-muted/50"
                  @click="openFilePicker"
                >
                  <Loader2 v-if="descriptionUploading" class="size-3.5 animate-spin" />
                  <Paperclip v-else class="size-3.5" />
                  Drop files here or click to attach
                </button>
              </template>
            </FileDropZone>
            <AttachmentList
              v-else
              :attachments="taskAttachments"
              :loading="taskAttachmentsLoading"
            />

            <ReactionBar :project-key="projectKey" :task-num="taskNum" class="mt-3" />
          </div>

          <!-- Subtasks (one level only, so not shown on a subtask itself) -->
          <div v-if="!isSubtask" class="space-y-3">
            <div class="flex items-center justify-between">
              <h2 class="text-sm font-semibold text-muted-foreground">
                Subtasks
                <span v-if="subtasks.length + subtasksHidden" class="ml-1 font-normal">({{ subtasks.length + subtasksHidden }})</span>
              </h2>
              <Button
                v-if="isMember"
                variant="outline"
                size="sm"
                class="h-7 gap-1.5"
                @click="showCreateSubtask = true"
              >
                <Plus class="size-3.5" />
                Add
              </Button>
            </div>
            <SubtaskList
              v-if="subtasks.length"
              :subtasks="subtasks"
              :project-key="projectKey"
              :states="states"
              :members="members"
              :labels="projectLabels"
              :is-member="isMember"
              :removable="isMember"
              :removing-id="detachingSubtaskId"
              @updated="onSubtaskUpdated"
              @remove="handleDetachSubtask"
            />
            <p v-else-if="!subtasksLoading && !subtasksHidden" class="text-sm italic text-muted-foreground">
              No subtasks yet.
            </p>
            <p v-if="subtasksHidden" class="text-sm text-muted-foreground">
              {{ subtasksHidden }} {{ subtasks.length ? "more " : "" }}{{ subtasksHidden === 1 ? "subtask" : "subtasks" }}
              in projects you can't access
            </p>
          </div>
          <p v-else-if="currentTask.parent_hidden" class="text-sm text-muted-foreground">
            This is a subtask of a task in a project you can't access.
          </p>

          <!-- Blockers -->
          <div v-for="section in blockerSections" :key="section.relation" class="space-y-3">
            <div class="flex items-center justify-between">
              <h2 class="text-sm font-semibold text-muted-foreground">
                {{ section.label }}
                <span v-if="section.tasks.length + section.hidden" class="ml-1 font-normal">({{ section.tasks.length + section.hidden }})</span>
              </h2>
              <Button
                v-if="isMember"
                variant="outline"
                size="sm"
                class="h-7 gap-1.5"
                @click="openBlockerPicker(section.relation)"
              >
                <Plus class="size-3.5" />
                Add
              </Button>
            </div>
            <SubtaskList
              v-if="section.tasks.length"
              :subtasks="section.tasks"
              :project-key="projectKey"
              :states="states"
              :members="members"
              :labels="projectLabels"
              :is-member="isMember"
              :removable="isMember"
              :removing-id="removingBlockerId"
              strike-resolved
              @updated="onBlockersChanged"
              @remove="handleRemoveBlocker"
            />
            <p v-else-if="!blockersLoading && !section.hidden" class="text-sm italic text-muted-foreground">
              {{ section.empty }}
            </p>
            <p v-if="section.hidden" class="text-sm text-muted-foreground">
              {{ section.hidden }} {{ section.tasks.length ? "more " : "" }}{{ section.hidden === 1 ? "task" : "tasks" }}
              in projects you can't access
            </p>
          </div>

          <Separator />

          <!-- Activity & Comments Combined -->
          <TaskActivityFeed
            :activities="activities"
            :comments="comments"
            :project-key="projectKey"
            :task-num="taskNum"
            :activities-loading="activitiesLoading"
            :comments-loading="commentsLoading"
            :is-member="isMember"
            :members="members"
            @refresh-comments="refreshComments"
            @refresh-activity="loadActivity"
          />
        </div>
      </div>
    </template>

    <!-- Move to project -->
    <MoveTaskDialog
      v-model:open="showMoveDialog"
      :project-key="projectKey"
      :task-num="taskNum"
      @moved="handleTaskMoved"
    />

    <!-- Create subtask -->
    <CreateTaskDialog
      v-model:open="showCreateSubtask"
      :project-key="projectKey"
      :states="states"
      :labels="projectLabels"
      :members="members"
      :parent-task-number="taskNum"
      @created="onSubtaskCreated"
    />

    <!-- Link blockers -->
    <AddTasksDialog
      v-model:open="showBlockerPicker"
      :project-key="projectKey"
      :collection-id="String(taskNum)"
      :title="blockerPickerCopy.title"
      :description="blockerPickerCopy.description"
      empty-hint="No linkable tasks found."
      :load-tasks="loadBlockerCandidates"
      :add-tasks="addSelectedBlockers"
      @added="onBlockersChanged"
    />

    <!-- Delete confirmation -->
    <Dialog v-model:open="showDeleteConfirm">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete Task</DialogTitle>
          <DialogDescription>
            Are you sure you want to delete
            <strong>{{ currentTask?.task_id }}</strong>?
            This action cannot be undone.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button
            variant="outline"
            :disabled="deleting"
            @click="showDeleteConfirm = false"
          >
            Cancel
          </Button>
          <Button
            variant="destructive"
            :disabled="deleting"
            @click="handleDelete"
          >
            <Loader2 v-if="deleting" class="mr-2 size-4 animate-spin" />
            Delete
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
