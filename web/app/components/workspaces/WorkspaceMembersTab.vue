<script setup lang="ts">
import { Search, Loader2, X, UserPlus, ChevronLeft, ChevronRight, Users } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { Workspace, WorkspaceMember, WorkspaceMemberProject, WorkspaceRole } from "~/types";

const props = defineProps<{
  workspace: Workspace;
  canManage: boolean;
}>();

const emit = defineEmits<{
  changed: [];
}>();

const { user } = useAuth();
const { fetchMembers, updateMemberRole, removeMember, listMemberProjects, listWorkspaces } =
  useWorkspaces();

const perPage = 25;
const items = ref<WorkspaceMember[]>([]);
const total = ref(0);
const page = ref(1);
const loading = ref(true);
const searchQuery = ref("");
const addOpen = ref(false);
const roleSaving = ref<string | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / perPage)));

async function load(p = page.value) {
  loading.value = true;
  const result = await fetchMembers(props.workspace.workspace_key, p, perPage, searchQuery.value.trim());
  loading.value = false;
  if (!result.success) {
    toast.error(result.error || "Failed to load members");
    return;
  }
  items.value = result.data ?? [];
  total.value = result.total ?? 0;
  page.value = p;
}

let debounceTimer: ReturnType<typeof setTimeout> | null = null;
watch(searchQuery, () => {
  if (debounceTimer) clearTimeout(debounceTimer);
  debounceTimer = setTimeout(() => load(1), 300);
});

watch(() => props.workspace.workspace_key, () => load(1));

function goToPage(p: number) {
  if (p < 1 || p > totalPages.value) return;
  load(p);
}

async function afterChange(member?: WorkspaceMember) {
  await load();
  emit("changed");
  if (member?.user_id === user.value?.id) await listWorkspaces();
}

async function handleRoleChange(member: WorkspaceMember, role: WorkspaceRole) {
  if (role === member.role) return;
  roleSaving.value = member.user_id;
  const result = await updateMemberRole(props.workspace.workspace_key, member.user_id, role);
  roleSaving.value = null;
  if (result.success) {
    toast.success(`Role updated to ${role}`);
    await afterChange(member);
  } else {
    toast.error(result.error || "Failed to update role");
  }
}

// Removing someone also removes them from every project in the workspace, so
// show which projects they'd lose before confirming.
const removing = ref<WorkspaceMember | null>(null);
const removingProjects = ref<WorkspaceMemberProject[]>([]);
const removeLoading = ref(false);
const removeImpactLoading = ref(false);

async function askRemove(member: WorkspaceMember) {
  removing.value = member;
  removingProjects.value = [];
  removeImpactLoading.value = true;
  const result = await listMemberProjects(props.workspace.workspace_key, member.user_id);
  removeImpactLoading.value = false;
  removingProjects.value = result.data ?? [];
}

async function confirmRemove() {
  const member = removing.value;
  if (!member) return;
  removeLoading.value = true;
  const result = await removeMember(props.workspace.workspace_key, member.user_id);
  removeLoading.value = false;
  if (result.success) {
    toast.success("Member removed");
    removing.value = null;
    if (items.value.length === 1 && page.value > 1) page.value -= 1;
    await afterChange(member);
  } else {
    toast.error(result.error || "Failed to remove member");
  }
}

onMounted(() => load(1));
onDataChanged(() => load());
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div class="relative w-full sm:max-w-sm">
        <Search class="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input v-model="searchQuery" placeholder="Search members..." class="pl-9" />
      </div>
      <Button v-if="canManage" class="gap-1.5" @click="addOpen = true">
        <UserPlus class="size-4" />
        Add members
      </Button>
    </div>

    <p class="text-sm text-muted-foreground">
      Only members can be added to this workspace's projects, and they can read every
      project here that isn't private. Admins manage members, settings and every project.
    </p>

    <div v-if="loading && items.length === 0" class="flex items-center justify-center py-12">
      <Loader2 class="size-8 animate-spin text-muted-foreground" />
    </div>

    <div
      v-else-if="items.length === 0"
      class="flex flex-col items-center justify-center rounded-lg border border-dashed py-12 text-center"
    >
      <Users class="size-8 text-muted-foreground" />
      <h3 class="mt-3 font-semibold">{{ searchQuery ? "No members found" : "No members yet" }}</h3>
    </div>

    <ul v-else class="divide-y rounded-lg border">
      <li v-for="m in items" :key="m.id" class="flex flex-wrap items-center gap-3 px-4 py-3">
        <NuxtLink
          :to="`/profile/${m.user_id}`"
          class="flex min-w-0 flex-1 items-center gap-3 transition-opacity hover:opacity-80"
        >
          <Avatar class="size-8">
            <AvatarImage v-if="m.avatar_url" :src="m.avatar_url" />
            <AvatarFallback class="text-xs" :seed="m.user_id">
              {{ m.first_name?.[0] }}{{ m.last_name?.[0] }}
            </AvatarFallback>
          </Avatar>
          <div class="min-w-0">
            <p class="truncate text-sm font-medium">{{ m.first_name }} {{ m.last_name }}</p>
            <p class="truncate text-xs text-muted-foreground">@{{ m.username }} · {{ m.email }}</p>
          </div>
        </NuxtLink>
        <template v-if="canManage">
          <Select
            :model-value="m.role"
            :disabled="roleSaving === m.user_id"
            @update:model-value="(v) => handleRoleChange(m, v as WorkspaceRole)"
          >
            <SelectTrigger
              size="sm"
              class="w-28 text-xs"
              :aria-label="`Role of ${m.first_name} ${m.last_name}`"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent align="end">
              <SelectItem value="member">Member</SelectItem>
              <SelectItem value="admin">Admin</SelectItem>
            </SelectContent>
          </Select>
          <Button
            variant="ghost"
            size="icon"
            class="size-8 text-muted-foreground hover:text-destructive"
            :aria-label="`Remove ${m.first_name} ${m.last_name}`"
            @click="askRemove(m)"
          >
            <X class="size-4" />
          </Button>
        </template>
        <Badge v-else :variant="m.role === 'admin' ? 'default' : 'secondary'" class="text-xs capitalize">
          {{ m.role }}
        </Badge>
      </li>
    </ul>

    <div v-if="items.length > 0" class="flex flex-col items-center justify-between gap-3 sm:flex-row">
      <p class="text-sm text-muted-foreground">
        {{ total }} member{{ total === 1 ? "" : "s" }}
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

    <AddMemberDialog
      v-if="canManage"
      v-model:open="addOpen"
      :workspace-key="workspace.workspace_key"
      :existing-member-ids="[]"
      @added="afterChange()"
    />

    <Dialog :open="!!removing" @update:open="(v) => { if (!v) removing = null; }">
      <DialogContent class="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Remove {{ removing?.first_name }} {{ removing?.last_name }}?</DialogTitle>
          <DialogDescription>
            They lose access to every project in "{{ workspace.name }}".
          </DialogDescription>
        </DialogHeader>
        <div v-if="removeImpactLoading" class="flex justify-center py-4">
          <Loader2 class="size-5 animate-spin text-muted-foreground" />
        </div>
        <div v-else-if="removingProjects.length > 0" class="space-y-2">
          <p class="text-sm">
            They will also be removed from {{ removingProjects.length }}
            project{{ removingProjects.length === 1 ? "" : "s" }}:
          </p>
          <ul class="max-h-48 space-y-1 overflow-y-auto rounded-md border p-2 text-sm">
            <li v-for="p in removingProjects" :key="p.project_key" class="flex items-center gap-2">
              <span class="font-mono text-xs text-muted-foreground">{{ p.project_key }}</span>
              <span class="truncate">{{ p.name }}</span>
              <span class="ml-auto text-xs capitalize text-muted-foreground">{{ p.role }}</span>
            </li>
          </ul>
        </div>
        <DialogFooter>
          <Button type="button" variant="outline" :disabled="removeLoading" @click="removing = null">
            Cancel
          </Button>
          <Button variant="destructive" :disabled="removeLoading || removeImpactLoading" @click="confirmRemove">
            <Loader2 v-if="removeLoading" class="mr-2 size-4 animate-spin" />
            Remove
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
