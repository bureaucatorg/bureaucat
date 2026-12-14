<script setup lang="ts">
import { Plus, Building2, Search, Loader2, ChevronLeft, ChevronRight } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Workspace } from "~/types";

definePageMeta({
  middleware: ["auth"],
});

useSeoMeta({ title: "Workspaces" });

const { isGlobalAdmin, fetchWorkspacePage, listWorkspaces } = useWorkspaces();

const perPage = 12;
const items = ref<Workspace[]>([]);
const total = ref(0);
const page = ref(1);
const totalPages = ref(0);
const loading = ref(true);
const searchQuery = ref("");
const showCreate = ref(false);

async function load(p = 1) {
  loading.value = true;
  const result = await fetchWorkspacePage(p, perPage, searchQuery.value.trim());
  loading.value = false;
  if (!result.success || !result.data) {
    toast.error(result.error || "Failed to load workspaces");
    return;
  }
  items.value = result.data.workspaces ?? [];
  total.value = result.data.total;
  page.value = result.data.page;
  totalPages.value = result.data.total_pages;
}

let debounceTimer: ReturnType<typeof setTimeout> | null = null;
watch(searchQuery, () => {
  if (debounceTimer) clearTimeout(debounceTimer);
  debounceTimer = setTimeout(() => load(1), 300);
});

function goToPage(p: number) {
  if (p < 1 || p > totalPages.value) return;
  load(p);
}

async function handleCreated() {
  await Promise.all([load(1), listWorkspaces()]);
}

onMounted(() => load(1));
onDataChanged(() => load(page.value));
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <Navbar />

    <main id="main-content" class="flex-1">
      <div class="mx-auto max-w-6xl px-6 py-8">
        <div class="mb-8 flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h1 class="flex items-center gap-3 text-3xl font-bold tracking-tight">
              <Building2 class="size-8" />
              Workspaces
            </h1>
            <p class="mt-2 text-muted-foreground">
              {{ isGlobalAdmin ? "Every workspace in this instance" : "Workspaces you belong to" }}
            </p>
          </div>
          <Button v-if="isGlobalAdmin" @click="showCreate = true">
            <Plus class="mr-2 size-4" />
            Create Workspace
          </Button>
        </div>

        <div class="relative mb-6 w-full sm:max-w-sm">
          <Search class="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input v-model="searchQuery" placeholder="Search workspaces..." class="pl-9" />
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
            <Building2 v-else class="size-8 text-muted-foreground" />
          </div>
          <h3 class="mt-4 text-lg font-semibold">
            {{ searchQuery ? "No workspaces found" : "No workspaces yet" }}
          </h3>
          <p v-if="!searchQuery && !isGlobalAdmin" class="mt-2 px-6 text-sm text-muted-foreground">
            Ask an admin to add you to a workspace.
          </p>
          <Button v-if="!searchQuery && isGlobalAdmin" class="mt-4" @click="showCreate = true">
            <Plus class="mr-2 size-4" />
            Create Workspace
          </Button>
        </div>

        <template v-else>
          <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <WorkspaceCard v-for="ws in items" :key="ws.id" :workspace="ws" />
          </div>

          <div class="mt-8 flex flex-col items-center justify-between gap-3 sm:flex-row">
            <p class="text-sm text-muted-foreground">
              {{ total }} workspace{{ total === 1 ? "" : "s" }}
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
      </div>
    </main>

    <CreateWorkspaceDialog v-model:open="showCreate" @created="handleCreated" />
  </div>
</template>
