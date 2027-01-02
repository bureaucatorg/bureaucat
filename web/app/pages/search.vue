<script setup lang="ts">
import { Search, ChevronLeft, ChevronRight, FileText, Shapes, ListTodo, CornerDownRight, X, Plus } from "lucide-vue-next";
import SearchFilterBuilder from "~/components/search/SearchFilterBuilder.vue";
import SearchQueryInput from "~/components/search/SearchQueryInput.vue";
import { taskHitHref, hasBodySnippet, taskMatchReason, pageMatchReason } from "~/types";

definePageMeta({
  middleware: ["auth"],
});

useSeoMeta({ title: "Search" });

const route = useRoute();
const router = useRouter();
const { result, loading, error, run } = useAdvancedSearch();

const q = computed(() => (typeof route.query.q === "string" ? route.query.q : ""));
const type = computed<"tasks" | "pages">(() => (route.query.type === "pages" ? "pages" : "tasks"));
const page = computed(() => {
  const p = Number(route.query.page);
  return Number.isInteger(p) && p > 0 ? p : 1;
});

const draft = ref(q.value);
watch(q, (v) => {
  if (v !== draft.value) draft.value = v;
});

function pushQuery(next: { q?: string; type?: "tasks" | "pages"; page?: number }) {
  const nq = next.q ?? q.value;
  const nt = next.type ?? type.value;
  const np = next.page ?? 1;
  router.replace({
    query: {
      q: nq.trim() || undefined,
      type: nt === "pages" ? "pages" : undefined,
      page: np > 1 ? String(np) : undefined,
    },
  });
}

let debounce: ReturnType<typeof setTimeout> | null = null;
// The input reports when the caret is inside a filter being typed; searching waits until it's finished.
const holding = ref(false);
watch([draft, holding], () => {
  if (debounce) clearTimeout(debounce);
  if (holding.value || draft.value.trim() === q.value.trim()) return;
  debounce = setTimeout(() => pushQuery({ q: draft.value }), 300);
});
function onSubmit() {
  if (debounce) clearTimeout(debounce);
  pushQuery({ q: draft.value });
}
onBeforeUnmount(() => {
  if (debounce) clearTimeout(debounce);
});

const addingFilter = ref(false);

// Filters go after the existing filters and before the free text, like GitHub's issue search.
function addToken(token: string) {
  addingFilter.value = false;
  const tokens = tokenizeSearch(draft.value);
  if (tokens.includes(token)) return;
  const isFilter = (t: string) => tokenOperator(t.replace(/^-/, "")) !== null;
  draft.value = [...tokens.filter(isFilter), token, ...tokens.filter((t) => !isFilter(t))].join(" ");
  onSubmit();
}

watch([q, type, page], () => run(q.value, type.value, page.value), { immediate: true });

const selectedProjects = computed(() =>
  (getOperator(draft.value, "project") ?? "")
    .split(",")
    .map((k) => k.trim().toUpperCase())
    .filter(Boolean),
);

const showSyntax = ref(false);
const syntax = [
  ["\"exact phrase\"", "Words in this order"],
  ["deploy -staging", "Leave out a word"],
  ["deploy OR release", "Either word"],
  ["project:ENG workspace:OPS", "Limit to a project or workspace"],
  ["state:open  state:\"In Review\"", "State type or state name"],
  ["is:open is:closed is:subtask is:overdue", "Task shortcuts"],
  ["has:attachment has:comment has:label", "Tasks that have something"],
  ["assignee:me assignee:none creator:me commenter:ravi", "People (username or me)"],
  ["label:bug priority:urgent,high", "Labels and priority (comma = any)"],
  ["created:>2026-11-01 updated:last_7_days", "Dates: >, >=, <, <=, a day or a range"],
  ["-label:wontfix", "A leading - negates any filter"],
];

const tasks = computed(() => result.value?.tasks ?? []);
const pages = computed(() => result.value?.pages ?? []);
const total = computed(() => result.value?.total ?? 0);
const totalPages = computed(() => Math.max(1, result.value?.total_pages ?? 1));
const isEmpty = computed(() => !loading.value && !error.value && !!q.value.trim() && total.value === 0);

function goToPage(p: number) {
  if (p < 1 || p > totalPages.value) return;
  pushQuery({ page: p });
  window.scrollTo({ top: 0 });
}

function formatDate(iso: string) {
  return new Date(iso).toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" });
}
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <Navbar />

    <main id="main-content" class="flex-1">
      <div class="mx-auto max-w-4xl px-4 py-8 sm:px-6">
        <h1 class="mb-6 flex items-center gap-3 text-2xl font-bold tracking-tight sm:text-3xl">
          <Search class="size-6 sm:size-7" />
          Search
        </h1>

        <SearchQueryInput
          v-model="draft"
          :type="type"
          :selected-projects="selectedProjects"
          :loading="loading"
          :autofocus="!q"
          @submit="onSubmit"
          @suggesting="(v) => (holding = v)"
        />

        <div class="mt-3 flex flex-wrap items-center gap-2">
          <Popover v-model:open="addingFilter">
            <PopoverTrigger as-child>
              <Button type="button" variant="outline" size="sm" class="h-8 gap-1.5">
                <Plus class="size-3.5" />
                Filter
              </Button>
            </PopoverTrigger>
            <PopoverContent align="start" class="w-auto p-0">
              <SearchFilterBuilder
                v-if="addingFilter"
                :type="type"
                :selected-projects="selectedProjects"
                @add="addToken"
                @cancel="addingFilter = false"
              />
            </PopoverContent>
          </Popover>

          <Button
            v-if="draft.trim()"
            type="button"
            variant="ghost"
            size="sm"
            class="h-8 text-muted-foreground"
            @click="() => { draft = ''; onSubmit(); }"
          >
            <X class="mr-1 size-3.5" />
            Clear
          </Button>

          <button
            type="button"
            class="ml-auto text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
            @click="showSyntax = !showSyntax"
          >
            {{ showSyntax ? "Hide syntax" : "Search syntax" }}
          </button>
        </div>

        <div v-if="showSyntax" class="relative mt-3 rounded-lg border bg-muted/20 p-4">
          <button
            type="button"
            class="absolute right-2 top-2 rounded p-1 text-muted-foreground hover:text-foreground"
            aria-label="Close syntax help"
            @click="showSyntax = false"
          >
            <X class="size-3.5" />
          </button>
          <dl class="grid gap-x-6 gap-y-2 text-xs sm:grid-cols-[auto_1fr]">
            <template v-for="[example, meaning] in syntax" :key="example">
              <dt class="font-mono text-foreground">{{ example }}</dt>
              <dd class="mb-2 text-muted-foreground sm:mb-0">{{ meaning }}</dd>
            </template>
          </dl>
        </div>

        <Tabs
          :model-value="type"
          class="mt-6"
          @update:model-value="(v) => pushQuery({ type: v === 'pages' ? 'pages' : 'tasks' })"
        >
          <TabsList>
            <TabsTrigger value="tasks" class="gap-1.5"><ListTodo class="size-3.5" />Tasks</TabsTrigger>
            <TabsTrigger value="pages" class="gap-1.5"><FileText class="size-3.5" />Pages</TabsTrigger>
          </TabsList>
        </Tabs>

        <div class="mt-4">
          <div v-if="!q.trim()" class="rounded-lg border border-dashed py-16 text-center text-sm text-muted-foreground">
            Search titles, descriptions, comments, attachment names and pages.<br />
            Typos are tolerated; closed tasks rank below open ones.
          </div>

          <div v-else-if="error" class="rounded-lg border border-destructive/40 bg-destructive/5 px-4 py-3 text-sm text-destructive">
            {{ error }}
          </div>

          <div v-else-if="isEmpty" class="rounded-lg border border-dashed py-16 text-center text-sm text-muted-foreground">
            No {{ type }} match <span class="text-foreground">"{{ q }}"</span>.
          </div>

          <template v-else-if="result">
            <p class="mb-2 text-xs text-muted-foreground">
              {{ total }} {{ type === "tasks" ? (total === 1 ? "task" : "tasks") : total === 1 ? "page" : "pages" }}
            </p>

            <div v-if="type === 'tasks'" class="divide-y overflow-hidden rounded-lg border" :class="{ 'opacity-60': loading }">
              <NuxtLink
                v-for="hit in tasks"
                :key="hit.id"
                :to="taskHitHref(hit)"
                class="block px-4 py-3 transition-colors hover:bg-muted/50"
              >
                <div class="flex items-start gap-3">
                  <span
                    class="mt-1.5 inline-block size-2 shrink-0 rounded-full"
                    :style="{ backgroundColor: schemeColor(hit.state_color) }"
                    :title="hit.state_name"
                  />
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                      <span
                        class="font-mono text-xs"
                        :class="hit.match?.source === 'key' ? 'rounded-sm bg-amber-500/20 px-0.5 text-foreground' : 'text-muted-foreground'"
                      >{{ hit.task_key }}</span>
                      <span class="min-w-0 text-sm font-medium" :class="{ 'text-muted-foreground line-through decoration-muted-foreground/40': hit.state_type === 'cancelled' }">
                        <SearchHighlight :parts="hit.match?.title" :text="hit.title" />
                      </span>
                      <span
                        v-if="taskMatchReason(hit.match)"
                        class="rounded border px-1.5 text-[10px] leading-4 text-muted-foreground"
                        :title="hit.match?.fuzzy ? 'No exact word matched; a title word is spelled similarly to your search' : undefined"
                      >
                        {{ taskMatchReason(hit.match) }}
                      </span>
                    </div>
                    <p v-if="hit.parent" class="mt-0.5 flex items-center gap-1 truncate text-xs text-muted-foreground">
                      <CornerDownRight class="size-3 shrink-0" />
                      <span class="font-mono">{{ hit.parent.task_key }}</span>
                      <span class="truncate">{{ hit.parent.title }}</span>
                    </p>
                    <SearchSnippet
                      v-if="hasBodySnippet(hit.match)"
                      class="mt-1"
                      :parts="hit.match.snippet"
                      :source="hit.match.source"
                      :author="hit.match.comment_author"
                      :lines="2"
                    />
                  </div>
                  <div class="hidden shrink-0 flex-col items-end gap-0.5 text-right text-[11px] text-muted-foreground sm:flex">
                    <span>{{ hit.state_name }}</span>
                    <span>{{ hit.project_key }} · {{ formatDate(hit.updated_at) }}</span>
                  </div>
                </div>
              </NuxtLink>
            </div>

            <div v-else class="divide-y overflow-hidden rounded-lg border" :class="{ 'opacity-60': loading }">
              <NuxtLink
                v-for="hit in pages"
                :key="hit.id"
                :to="`/projects/${hit.project_key}/pages/${hit.page_number}`"
                class="block px-4 py-3 transition-colors hover:bg-muted/50"
              >
                <div class="flex items-start gap-3">
                  <component :is="hit.kind === 'canvas' ? Shapes : FileText" class="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                      <span class="min-w-0 text-sm font-medium">
                        <SearchHighlight :parts="hit.title_highlight" :text="hit.title" />
                      </span>
                      <span v-if="pageMatchReason(hit)" class="rounded border px-1.5 text-[10px] leading-4 text-muted-foreground">
                        {{ pageMatchReason(hit) }}
                      </span>
                    </div>
                    <SearchSnippet v-if="hit.snippet?.length" class="mt-1" :parts="hit.snippet" :lines="2" />
                  </div>
                  <span class="hidden shrink-0 text-[11px] text-muted-foreground sm:inline">
                    {{ hit.project_key }} · {{ formatDate(hit.updated_at) }}
                  </span>
                </div>
              </NuxtLink>
            </div>

            <div v-if="totalPages > 1" class="mt-6 flex items-center justify-center gap-2 sm:justify-end">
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
          </template>
        </div>
      </div>
    </main>
  </div>
</template>
