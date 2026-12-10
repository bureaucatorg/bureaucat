<script setup lang="ts">
import { Trash2, Loader2, ChevronLeft, ChevronRight, Sparkles, Search, X } from "lucide-vue-next";

definePageMeta({
  middleware: ["admin"],
});

useSeoMeta({ title: "Manage Tokens" });

const { listTokens, revokeToken, cleanupExpiredTokens } = useAdmin();

interface TokenInfo {
  id: string;
  user_id: string;
  username: string;
  email: string;
  created_at: string;
  expires_at: string;
}

// State
const tokens = ref<TokenInfo[]>([]);
const loading = ref(true);
const page = ref(1);
const perPage = ref(20);
const total = ref(0);
const totalPages = ref(0);
const error = ref<string | null>(null);
const searchQuery = ref("");
let searchDebounce: ReturnType<typeof setTimeout> | null = null;

// Revoke dialog state
const showRevokeDialog = ref(false);
const revokeLoading = ref(false);
const tokenToRevoke = ref<TokenInfo | null>(null);

// Cleanup state
const cleanupLoading = ref(false);

async function fetchTokens() {
  loading.value = true;
  error.value = null;
  const result = await listTokens(page.value, perPage.value, searchQuery.value.trim());
  if (result.success && result.data) {
    tokens.value = result.data.tokens || [];
    total.value = result.data.total;
    totalPages.value = result.data.total_pages;
  } else {
    error.value = result.error || "Failed to fetch tokens";
  }
  loading.value = false;
}

function onSearchInput() {
  if (searchDebounce) clearTimeout(searchDebounce);
  searchDebounce = setTimeout(() => {
    page.value = 1;
    fetchTokens();
  }, 300);
}

function clearSearch() {
  searchQuery.value = "";
  page.value = 1;
  fetchTokens();
}

function confirmRevoke(token: TokenInfo) {
  tokenToRevoke.value = token;
  showRevokeDialog.value = true;
}

async function handleRevokeToken() {
  if (!tokenToRevoke.value) return;

  revokeLoading.value = true;
  const result = await revokeToken(tokenToRevoke.value.id);
  revokeLoading.value = false;

  if (result.success) {
    showRevokeDialog.value = false;
    tokenToRevoke.value = null;
    await fetchTokens();
  } else {
    error.value = result.error || "Failed to revoke token";
  }
}

async function handleCleanup() {
  cleanupLoading.value = true;
  error.value = null;
  const result = await cleanupExpiredTokens();
  cleanupLoading.value = false;

  if (result.success) {
    // Show success message (could use toast)
    await fetchTokens();
  } else {
    error.value = result.error || "Failed to cleanup tokens";
  }
}

function formatDate(dateStr: string) {
  return new Date(dateStr).toLocaleString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

// Pagination
function prevPage() {
  if (page.value > 1) {
    page.value--;
    fetchTokens();
  }
}

function nextPage() {
  if (page.value < totalPages.value) {
    page.value++;
    fetchTokens();
  }
}

onMounted(() => {
  fetchTokens();
});
</script>

<template>
  <AdminPage
    title="Sessions"
    description="Active refresh tokens across all users."
  >
    <template #actions>
      <Button size="sm" variant="outline" :disabled="cleanupLoading" @click="handleCleanup">
        <Loader2 v-if="cleanupLoading" class="size-3.5 animate-spin" />
        <Sparkles v-else class="size-3.5" />
        Clean up expired
      </Button>
    </template>

    <div v-if="error" role="alert" class="mb-4 rounded-md bg-destructive/10 p-3 text-sm text-destructive">
      {{ error }}
    </div>

    <div class="mb-4 relative">
      <Search class="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
      <Input
        v-model="searchQuery"
        placeholder="Search by username or email..."
        class="pl-9 pr-9"
        @input="onSearchInput"
      />
      <button
        v-if="searchQuery"
        aria-label="Clear search"
        class="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 rounded-sm outline-none"
        @click="clearSearch"
      >
        <X class="size-4" />
      </button>
    </div>

    <div class="overflow-hidden rounded-lg border bg-card">
      <Table>
        <TableHeader>
          <TableRow class="bg-muted/40 hover:bg-muted/40">
            <TableHead class="h-9 px-4 text-xs font-medium text-muted-foreground">User</TableHead>
            <TableHead class="h-9 px-4 text-xs font-medium text-muted-foreground">Email</TableHead>
            <TableHead class="h-9 px-4 text-xs font-medium text-muted-foreground">Created</TableHead>
            <TableHead class="h-9 px-4 text-xs font-medium text-muted-foreground">Expires</TableHead>
            <TableHead class="h-9 px-4 text-xs font-medium text-muted-foreground w-[100px]">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-if="loading">
            <TableCell colspan="5" class="py-8 text-center">
              <Loader2 class="mx-auto size-5 animate-spin text-muted-foreground" />
            </TableCell>
          </TableRow>
          <TableRow v-else-if="tokens.length === 0">
            <TableCell colspan="5" class="py-8 text-center text-muted-foreground">
              {{ searchQuery ? "No sessions match your search" : "No active tokens found" }}
            </TableCell>
          </TableRow>
          <TableRow v-for="token in tokens" :key="token.id">
            <TableCell class="px-4 py-2 font-medium">{{ token.username }}</TableCell>
            <TableCell class="px-4 py-2">{{ token.email }}</TableCell>
            <TableCell class="px-4 py-2">{{ formatDate(token.created_at) }}</TableCell>
            <TableCell class="px-4 py-2">{{ formatDate(token.expires_at) }}</TableCell>
            <TableCell class="px-4 py-2">
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label="Revoke token"
                class="text-destructive hover:text-destructive"
                @click="confirmRevoke(token)"
              >
                <Trash2 class="size-4" />
              </Button>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
      <div class="flex flex-wrap items-center justify-between gap-2 border-t bg-muted/40 px-4 py-2">
        <p class="text-xs text-muted-foreground">
          Showing {{ tokens.length }} of {{ total }} active tokens
        </p>
        <div class="flex items-center gap-2">
          <Button variant="outline" size="icon-sm" aria-label="Previous page" :disabled="page === 1" @click="prevPage">
            <ChevronLeft class="size-4" />
          </Button>
          <span class="text-xs tabular-nums text-muted-foreground">Page {{ page }} of {{ totalPages || 1 }}</span>
          <Button variant="outline" size="icon-sm" aria-label="Next page" :disabled="page >= totalPages" @click="nextPage">
            <ChevronRight class="size-4" />
          </Button>
        </div>
      </div>
    </div>

    <!-- Revoke Confirmation Dialog -->
    <Dialog v-model:open="showRevokeDialog">
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Revoke Token</DialogTitle>
          <DialogDescription>
            Are you sure you want to revoke the token for "{{ tokenToRevoke?.username }}"?
            This will log them out of that session.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" @click="showRevokeDialog = false" :disabled="revokeLoading">
            Cancel
          </Button>
          <Button variant="destructive" :disabled="revokeLoading" @click="handleRevokeToken">
            <Loader2 v-if="revokeLoading" class="mr-2 size-4 animate-spin" />
            Revoke
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </AdminPage>
</template>
