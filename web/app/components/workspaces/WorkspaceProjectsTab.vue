<script setup lang="ts">
import { Plus, FolderKanban, Search, Loader2, ChevronLeft, ChevronRight } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Project, Workspace } from "~/types";

const props = defineProps<{
  workspace: Workspace;
  canManage: boolean;
}>();

const { listWorkspaceProjects } = useWorkspaces();

const perPage = 12;
const items = ref<Project[]>([]);
const total = ref(0);
const page = ref(1);
const totalPages = ref(0);
const loading = ref(true);
const searchQuery = ref("");
const showCreate = ref(false);

async function load(p = 1) {
  loading.value = true;
  const result = await listWorkspaceProjects(props.workspace.id, p, perPage, searchQuery.value.trim());
  loading.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to load projects");
    return;
  }
  items.value = result.data.projects ?? [];
  total.value = result.data.total;
  page.value = result.data.page;
  totalPages.value = result.data.total_pages;
}

let debounceTimer: ReturnType<typeof setTimeout> | null = null;
watch(searchQuery, () => {
  if (debounceTimer) clearTimeout(debounceTimer);
  debounceTimer = setTimeout(() => load(1), 300);
});

watch(() => props.workspace.id, () => load(1));

function goToPage(p: number) {
  if (p < 1 || p > totalPages.value) return;
  load(p);
}

async function handleCreated() {
  await load(1);
}

onMounted(() => load(1));
onDataChanged(() => load(page.value));
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div class="relative w-full sm:max-w-sm">
        <Search class="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input v-model="searchQuery" placeholder="Search projects..." class="pl-9" />
      </div>
      <Button v-if="canManage" @click="showCreate = true">
        <Plus class="mr-2 size-4" />
        Create Project
      </Button>
    </div>

    <div v-if="loading && items.length === 0" class="flex items-center justify-center py-12">
      <Loader2 class="size-8 animate-spin text-muted-foreground" />
    </div>

    <div
      v-else-if="items.length === 0"
      class="flex flex-col items-center justify-center rounded-lg border border-dashed py-16 text-center"
    >
      <div class="flex size-16 items-center justify-center rounded-full bg-muted">
        <Search v-if="searchQuery" class="size-8 text-muted-foreground" />
        <FolderKanban v-else class="size-8 text-muted-foreground" />
      </div>
      <h3 class="mt-4 text-lg font-semibold">
        {{ searchQuery ? "No projects found" : "No projects you can see here" }}
      </h3>
      <p v-if="!searchQuery && !canManage" class="mt-2 px-6 text-sm text-muted-foreground">
        Private projects only show up once you're added to them.
      </p>
    </div>

    <template v-else>
      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <ProjectCard v-for="project in items" :key="project.id" :project="project" />
      </div>

      <div class="flex flex-col items-center justify-between gap-3 sm:flex-row">
        <p class="text-sm text-muted-foreground">
          {{ total }} project{{ total === 1 ? "" : "s" }}
        </p>
        <div v-if="totalPages > 1" class="flex items-center gap-2">
          <Button variant="outline" size="sm" :disabled="page <= 1" @click="goToPage(page - 1)">
            <ChevronLeft class="mr-1 size-4" />
            Prev
          </Button>
          <span class="text-sm text-muted-foreground">Page {{ page }} of {{ totalPages }}</span>
          <Button variant="outline" size="sm" :disabled="page >= totalPages" @click="goToPage(page + 1)">
            Next
            <ChevronRight class="ml-1 size-4" />
          </Button>
        </div>
      </div>
    </template>

    <CreateProjectDialog
      v-model:open="showCreate"
      :workspace-id="workspace.id"
      @created="handleCreated"
    />
  </div>
</template>
