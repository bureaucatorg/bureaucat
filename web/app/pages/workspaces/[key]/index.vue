<script setup lang="ts">
import { ChevronLeft, FolderKanban, Users, Settings, Loader2, Link, Check } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Workspace } from "~/types";

definePageMeta({
  middleware: ["auth"],
});

const route = useRoute();
const router = useRouter();
const workspaceKey = computed(() => String(route.params.key));

const { getWorkspace, canManage, currentWorkspace, setCurrentWorkspace, listWorkspaces } =
  useWorkspaces();

const workspace = ref<Workspace | null>(null);
const loading = ref(true);
const error = ref<string | null>(null);
const isMissing = computed(() => /not found|not a workspace member/i.test(error.value || ""));
const manageable = computed(() => canManage(workspace.value));

useSeoMeta({ title: () => workspace.value?.name ?? "Workspace" });

const validTabs = ["projects", "members", "settings"] as const;
const activeTab = computed({
  get: () => {
    const tab = route.query.tab as string;
    if (tab === "settings" && !manageable.value) return "projects";
    return (validTabs as readonly string[]).includes(tab) ? tab : "projects";
  },
  set: (value: string) => {
    router.replace({ query: { ...route.query, tab: value === "projects" ? undefined : value } });
  },
});

async function load() {
  loading.value = true;
  error.value = null;
  const result = await getWorkspace(workspaceKey.value);
  loading.value = false;
  if (!result.success || !result.data) {
    workspace.value = null;
    error.value = result.error || "Failed to load workspace";
    return;
  }
  workspace.value = result.data;
  // Keep the sidebar switcher on the workspace being viewed.
  if (currentWorkspace.value?.id !== result.data.id) setCurrentWorkspace(result.data);
}

async function refreshAfterChange() {
  const result = await getWorkspace(workspaceKey.value);
  if (result.success && result.data) workspace.value = result.data;
}

async function handleUpdated(updated: Workspace) {
  workspace.value = updated;
  await listWorkspaces();
}

const copied = ref(false);
function copyLink() {
  navigator.clipboard.writeText(window.location.href);
  copied.value = true;
  toast.success("Link copied");
  setTimeout(() => { copied.value = false; }, 2000);
}

watch(workspaceKey, load);
onMounted(load);
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <Navbar />

    <main id="main-content" class="flex-1">
      <div class="mx-auto max-w-6xl px-6 py-8">
        <div v-if="loading" class="flex items-center justify-center py-20">
          <Loader2 class="size-8 animate-spin text-muted-foreground" />
        </div>

        <NotFoundState
          v-else-if="error"
          :code="isMissing ? 404 : '!'"
          :title="isMissing ? 'Workspace not found' : 'Could not open this workspace'"
          :message="isMissing
            ? 'No workspace is registered under this key, or you are not a member of it.'
            : error"
          :reference="workspaceKey"
          :stamp="isMissing ? 'NOT ON FILE' : 'RETURNED'"
        >
          <template #actions>
            <Button as-child>
              <NuxtLink to="/workspaces">All workspaces</NuxtLink>
            </Button>
            <Button variant="outline" @click="load">Try again</Button>
          </template>
        </NotFoundState>

        <template v-else-if="workspace">
          <nav class="mb-4 flex items-center gap-2 text-sm text-muted-foreground">
            <ChevronLeft class="size-4" />
            <NuxtLink to="/workspaces" class="hover:text-foreground">Workspaces</NuxtLink>
            <span>/</span>
            <span class="font-semibold text-amber-600 dark:text-amber-500">
              {{ workspace.workspace_key }}
            </span>
            <button
              aria-label="Copy link"
              class="ml-1 rounded-md p-1 text-muted-foreground/50 outline-none hover:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
              @click="copyLink"
            >
              <Check v-if="copied" class="size-3.5 text-emerald-500" />
              <Link v-else class="size-3.5" />
            </button>
          </nav>

          <div class="flex items-start gap-4">
            <span
              class="flex size-14 shrink-0 items-center justify-center rounded-xl bg-amber-500/10 font-mono text-lg font-semibold text-amber-700 dark:text-amber-400"
            >
              {{ workspace.workspace_key.slice(0, 2) }}
            </span>
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <h1 class="text-2xl font-bold tracking-tight">{{ workspace.name }}</h1>
                <Badge
                  v-if="workspace.role"
                  :variant="workspace.role === 'admin' ? 'default' : 'secondary'"
                  class="text-xs capitalize"
                >
                  {{ workspace.role }}
                </Badge>
              </div>
              <p v-if="workspace.description" class="mt-1 text-sm text-muted-foreground">
                {{ workspace.description }}
              </p>
            </div>
          </div>

          <Tabs v-model="activeTab" activation-mode="manual" class="mt-6">
            <TabsList class="max-w-full justify-start overflow-x-auto">
              <TabsTrigger value="projects" class="gap-2">
                <FolderKanban class="size-4" />
                Projects
              </TabsTrigger>
              <TabsTrigger value="members" class="gap-2">
                <Users class="size-4" />
                Members
              </TabsTrigger>
              <TabsTrigger v-if="manageable" value="settings" class="gap-2">
                <Settings class="size-4" />
                Settings
              </TabsTrigger>
            </TabsList>

            <TabsContent value="projects" class="mt-6">
              <WorkspaceProjectsTab :workspace="workspace" :can-manage="manageable" />
            </TabsContent>
            <TabsContent value="members" class="mt-6">
              <WorkspaceMembersTab
                :workspace="workspace"
                :can-manage="manageable"
                @changed="refreshAfterChange"
              />
            </TabsContent>
            <TabsContent v-if="manageable" value="settings" class="mt-6">
              <WorkspaceSettings :workspace="workspace" @updated="handleUpdated" />
            </TabsContent>
          </Tabs>
        </template>
      </div>
    </main>
  </div>
</template>
