<script setup lang="ts">
import { Loader2, Trash2, Lock, Check, Link, Cloud } from "lucide-vue-next";
import { toast } from "vue-sonner";
import { marked } from "marked";
import { renderRichText } from "~/utils/markdown";

const renderer = new marked.Renderer();
renderer.link = ({ href, title, text }) => {
  const titleAttr = title ? ` title="${title}"` : "";
  return `<a href="${href}"${titleAttr} target="_blank" rel="noopener noreferrer">${text}</a>`;
};
marked.setOptions({ breaks: true, gfm: true, renderer });

definePageMeta({
  middleware: ["auth"],
});

const route = useRoute();
const router = useRouter();

const projectKey = computed(() => route.params.key as string);
const pageNum = computed(() => parseInt(route.params.num as string));

const { currentProject, members, getProject, listMembers } = useProjects();
const { currentPage, getPage, updatePage, deletePage, clearCurrent } = usePages();
const { uploadFiles } = useFileAttach();

useHead({
  title: computed(() => currentPage.value?.title ?? `${projectKey.value} page`),
});

const loading = ref(true);
const error = ref<string | null>(null);
const deleting = ref(false);
const showDeleteConfirm = ref(false);
const copiedLink = ref(false);

// Editable state, kept in sync with the server via debounced autosave.
const title = ref("");
const content = ref("");
const lastSaved = reactive({ title: "", content: "" });
const ready = ref(false);
type SaveStatus = "idle" | "pending" | "saving" | "saved";
const saveStatus = ref<SaveStatus>("idle");
let saveTimer: ReturnType<typeof setTimeout> | null = null;

const isCanvas = computed(() => currentPage.value?.kind === "canvas");
const canvasSaved = ref(true);
const canvasBoard = ref<{ flush: () => Promise<boolean> } | null>(null);
const displayedStatus = computed(() =>
  isCanvas.value && !canvasSaved.value && saveStatus.value === "saved" ? "saving" : saveStatus.value
);

const statusLabel = computed(() =>
  displayedStatus.value === "saving" ? "Saving…" : displayedStatus.value === "pending" ? "Unsaved changes" : "Saved"
);

const isDisabled = computed(() => currentProject.value?.disabled ?? false);
const isMember = computed(
  () =>
    !isDisabled.value &&
    (currentProject.value?.role === "admin" || currentProject.value?.role === "member")
);

const renderedContent = computed(() => {
  const c = currentPage.value?.content;
  return renderRichText(c);
});

async function loadData() {
  loading.value = true;
  error.value = null;

  if (!currentProject.value || currentProject.value.project_key !== projectKey.value) {
    const projectResult = await getProject(projectKey.value);
    if (!projectResult.success) {
      error.value = projectResult.error || "Failed to load project";
      loading.value = false;
      return;
    }
  }

  const pageResult = await getPage(projectKey.value, pageNum.value);
  if (!pageResult.success || !pageResult.data) {
    error.value = pageResult.error || "Page not found";
    loading.value = false;
    return;
  }

  title.value = pageResult.data.title;
  content.value = pageResult.data.content;
  lastSaved.title = pageResult.data.title;
  lastSaved.content = pageResult.data.content;
  saveStatus.value = "saved";

  await listMembers(projectKey.value);
  loading.value = false;
  // Defer enabling autosave until after the initial values settle so the
  // editor's own content-sync doesn't trigger a spurious save.
  nextTick(() => (ready.value = true));
}

function scheduleSave() {
  if (saveTimer) clearTimeout(saveTimer);
  saveTimer = setTimeout(flushSave, 1000);
}

async function flushSave() {
  if (saveTimer) {
    clearTimeout(saveTimer);
    saveTimer = null;
  }
  const nextTitle = title.value.trim();
  // Title is required; hold off (and keep the pending indicator) until non-empty.
  if (!nextTitle) return;
  if (nextTitle === lastSaved.title && content.value === lastSaved.content) {
    saveStatus.value = "saved";
    return;
  }
  saveStatus.value = "saving";
  const result = await updatePage(projectKey.value, pageNum.value, {
    title: nextTitle,
    ...(isCanvas.value ? {} : { content: content.value }),
  });
  if (result.success) {
    lastSaved.title = nextTitle;
    lastSaved.content = content.value;
    saveStatus.value = "saved";
  } else {
    saveStatus.value = "pending";
    toast.error(result.error || "Failed to save");
  }
}

watch([title, content], () => {
  if (!ready.value || !isMember.value) return;
  saveStatus.value = "pending";
  scheduleSave();
});

async function handleDelete() {
  deleting.value = true;
  const result = await deletePage(projectKey.value, pageNum.value);
  deleting.value = false;
  if (!result.success) {
    toast.error(result.error || "Failed to delete page");
    return;
  }
  showDeleteConfirm.value = false;
  toast.success("Page deleted");
  router.push(`/projects/${projectKey.value}?tab=pages`);
}

function formatDate(dateStr: string): string {
  return new Date(dateStr).toLocaleDateString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
}

function copyLink() {
  navigator.clipboard.writeText(window.location.href);
  copiedLink.value = true;
  toast.success("Link copied");
  setTimeout(() => {
    copiedLink.value = false;
  }, 2000);
}

onMounted(loadData);

onBeforeRouteLeave(async () => {
  if (!canvasBoard.value || (await canvasBoard.value.flush())) return true;
  return window.confirm("Some canvas changes haven't been saved yet. Leave anyway?");
});

// Skipped while local edits are unsaved so they are never overwritten.
onDataChanged(async () => {
  if (loading.value || error.value || saveStatus.value === "pending" || saveStatus.value === "saving") return;
  const result = await getPage(projectKey.value, pageNum.value);
  if (!result.success || !result.data || saveStatus.value === "pending" || saveStatus.value === "saving") return;
  if (result.data.title === lastSaved.title && result.data.content === lastSaved.content) return;
  ready.value = false;
  title.value = lastSaved.title = result.data.title;
  content.value = lastSaved.content = result.data.content;
  nextTick(() => (ready.value = true));
});
onBeforeUnmount(() => {
  // Flush any pending edits on navigation away (fire-and-forget).
  if (saveStatus.value === "pending") flushSave();
  clearCurrent();
});
</script>

<template>
  <div class="flex flex-col" :class="isCanvas ? 'h-dvh' : 'min-h-screen'">
    <Navbar />

    <main id="main-content" class="flex-1" :class="isCanvas && 'min-h-0'">
      <div :class="isCanvas ? 'flex h-full flex-col' : 'mx-auto max-w-6xl px-6 py-8'">
        <!-- Loading -->
        <div v-if="loading" class="flex items-center justify-center py-20">
          <Loader2 class="size-8 animate-spin text-muted-foreground" />
        </div>

        <!-- Error -->
        <div v-else-if="error" class="flex flex-col items-center justify-center py-20">
          <p class="text-lg text-destructive">{{ error }}</p>
          <Button class="mt-4" variant="outline" as-child>
            <NuxtLink :to="`/projects/${projectKey}?tab=pages`">
              Back to Pages
            </NuxtLink>
          </Button>
        </div>

        <!-- Canvas: one slim bar, then the board edge to edge -->
        <template v-else-if="currentPage && isCanvas">
          <div class="flex h-10 shrink-0 items-center gap-2 border-b px-3 text-sm text-muted-foreground">
            <NuxtLink
              :to="`/projects/${projectKey}`"
              class="shrink-0 font-semibold text-amber-600 hover:text-amber-700 dark:text-amber-500 dark:hover:text-amber-400"
            >
              {{ projectKey }}
            </NuxtLink>
            <span>/</span>
            <NuxtLink :to="`/projects/${projectKey}?tab=pages`" class="shrink-0 hover:text-foreground">Pages</NuxtLink>
            <span>/</span>
            <input
              v-if="isMember"
              v-model="title"
              aria-label="Title"
              placeholder="Untitled"
              class="min-w-0 flex-1 rounded-sm border-0 bg-transparent p-0 font-semibold text-foreground outline-none placeholder:text-muted-foreground/50 focus-visible:ring-2 focus-visible:ring-ring"
            />
            <h1 v-else class="min-w-0 flex-1 truncate font-semibold text-foreground">{{ currentPage.title }}</h1>

            <span
              v-if="isDisabled"
              class="flex shrink-0 items-center gap-1 text-xs text-amber-700 dark:text-amber-400"
              title="This project is disabled. An admin can re-enable it in Settings."
            >
              <Lock class="size-3.5" />
              Read-only
            </span>
            <span v-if="isMember" class="flex shrink-0 items-center gap-1 text-xs" :title="statusLabel">
              <Loader2 v-if="displayedStatus === 'saving'" class="size-3.5 animate-spin" />
              <Cloud v-else class="size-3.5" />
              <span class="sr-only sm:not-sr-only">{{ statusLabel }}</span>
            </span>
            <Button variant="ghost" size="icon" aria-label="Copy link" class="size-7 shrink-0" @click="copyLink">
              <Check v-if="copiedLink" class="size-4 text-emerald-500" />
              <Link v-else class="size-4" />
            </Button>
            <Button
              v-if="isMember"
              variant="ghost"
              size="icon"
              aria-label="Delete page"
              class="size-7 shrink-0 hover:text-destructive"
              @click="showDeleteConfirm = true"
            >
              <Trash2 class="size-4" />
            </Button>
          </div>
          <div class="relative min-h-0 flex-1 overflow-hidden">
            <LazyCanvasBoard
              :key="currentPage.id"
              ref="canvasBoard"
              :project-key="projectKey"
              :page-num="pageNum"
              :read-only="!isMember"
              @saved="canvasSaved = $event"
            />
          </div>
        </template>

        <!-- Document -->
        <template v-else-if="currentPage">
          <!-- Breadcrumb -->
          <nav class="mb-6 flex items-center gap-2 text-sm text-muted-foreground">
            <NuxtLink to="/projects" class="hover:text-foreground">Projects</NuxtLink>
            <span>/</span>
            <NuxtLink
              :to="`/projects/${projectKey}`"
              class="font-semibold text-amber-600 hover:text-amber-700 dark:text-amber-500 dark:hover:text-amber-400"
            >
              {{ projectKey }}
            </NuxtLink>
            <span>/</span>
            <NuxtLink
              :to="`/projects/${projectKey}?tab=pages`"
              class="hover:text-foreground"
            >
              Pages
            </NuxtLink>
            <button
              aria-label="Copy link"
              class="ml-1 rounded-md p-1 text-muted-foreground/50 hover:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
              @click="copyLink"
            >
              <Check v-if="copiedLink" class="size-3.5 text-emerald-500" />
              <Link v-else class="size-3.5" />
            </button>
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

          <!-- Title -->
          <div class="flex items-start justify-between gap-3">
            <input
              v-if="isMember"
              v-model="title"
              placeholder="Untitled"
              class="w-full border-0 bg-transparent p-0 text-3xl font-bold outline-none placeholder:text-muted-foreground/50"
            />
            <h1 v-else class="text-3xl font-bold">{{ currentPage.title }}</h1>

            <Button
              v-if="isMember"
              variant="ghost"
              size="icon"
              aria-label="Delete page"
              class="mt-1 size-8 shrink-0 text-muted-foreground hover:text-destructive"
              @click="showDeleteConfirm = true"
            >
              <Trash2 class="size-4" />
            </Button>
          </div>

          <!-- Meta + autosave status -->
          <div class="mt-1.5 flex items-center gap-2 text-xs text-muted-foreground">
            <span>
              Created by {{ currentPage.creator_first_name }}
              {{ currentPage.creator_last_name }} · Updated
              {{ formatDate(currentPage.updated_at) }}
            </span>
            <template v-if="isMember">
              <span>·</span>
              <span class="flex items-center gap-1">
                <Loader2
                  v-if="displayedStatus === 'saving'"
                  class="size-3 animate-spin"
                />
                <Cloud v-else class="size-3" />
                <span>
                  {{ statusLabel }}
                </span>
              </span>
            </template>
          </div>

          <!-- Content -->
          <div class="mt-6">
            <TiptapEditor
              v-if="isMember"
              v-model="content"
              borderless
              :members="members"
              :upload-handler="uploadFiles"
            />
            <div
              v-else-if="currentPage.content"
              class="prose prose-sm max-w-none dark:prose-invert"
              v-html="renderedContent"
            />
            <p v-else class="text-sm italic text-muted-foreground">
              This page has no content yet.
            </p>
          </div>
        </template>
      </div>
    </main>

    <Dialog v-model:open="showDeleteConfirm">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Delete page</DialogTitle>
          <DialogDescription>
            This will delete "{{ currentPage?.title }}". This action cannot be undone.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" :disabled="deleting" @click="showDeleteConfirm = false">
            Cancel
          </Button>
          <Button variant="destructive" :disabled="deleting" @click="handleDelete">
            <Loader2 v-if="deleting" class="mr-2 size-4 animate-spin" />
            Delete
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
