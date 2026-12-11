<script setup lang="ts">
import { Loader2, Users, LayoutGrid, ListTodo, GitBranch, FileText, Building2, Paperclip, HardDrive, Mail, Ban, Link2, Bot, UserCheck, MessageSquare, Workflow as WorkflowIcon } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { DateValue } from "@internationalized/date";
import type { AdminStats } from "~/composables/useAdmin";
import { formatBytes, statsRangeLabel, statsToday, titleCase, toIsoDay, type RankItem, type SplitRankItem, type SplitRankSort, type StatsBar } from "~/utils/stats";

definePageMeta({
  middleware: ["admin"],
});

useSeoMeta({ title: "Stats" });

const { getStats } = useAdmin();

const loading = ref(true);
const stats = ref<AdminStats | null>(null);

// Range selection (defaults to the trailing 30 days).
const toDate = ref<DateValue>(statsToday());
const fromDate = ref<DateValue>(statsToday().subtract({ days: 29 }));
const rangeLabel = computed(() => statsRangeLabel(fromDate.value, toDate.value));

async function loadStats() {
  loading.value = true;
  const result = await getStats(toIsoDay(fromDate.value), toIsoDay(toDate.value));
  loading.value = false;

  if (result.success && result.data) {
    stats.value = result.data;
  } else {
    toast.error(result.error || "Failed to load stats");
  }
}

// Reload the per-day series whenever the range changes.
watch([fromDate, toDate], loadStats);

onMounted(loadStats);

const totalCards = computed(() => {
  const t = stats.value?.totals;
  if (!t) return [];
  return [
    { label: "Workspaces", value: t.workspaces.toLocaleString(), icon: Building2 },
    { label: "Projects", value: t.projects.toLocaleString(), icon: LayoutGrid },
    { label: "Tasks", value: t.tasks.toLocaleString(), icon: ListTodo },
    { label: "Subtasks", value: t.subtasks.toLocaleString(), icon: GitBranch },
    { label: "Blocked tasks", value: t.blocked_tasks.toLocaleString(), icon: Ban },
    { label: "Blocking tasks", value: t.blocking_tasks.toLocaleString(), icon: Link2 },
    { label: "Pages", value: t.pages.toLocaleString(), icon: FileText },
    { label: "Users", value: t.users.toLocaleString(), icon: Users },
    {
      label: "Email notifications enabled",
      value: `${t.email_notification_users.toLocaleString()} / ${t.users.toLocaleString()}`,
      icon: Mail,
    },
    { label: "Attachments", value: t.attachments.toLocaleString(), icon: Paperclip },
    { label: "Attachments size", value: formatBytes(t.attachments_bytes), icon: HardDrive },
    { label: "AI conversations", value: t.ai_conversations.toLocaleString(), icon: Bot },
    {
      label: "AI via Mattermost",
      value: `${t.ai_mattermost_conversations.toLocaleString()} / ${t.ai_conversations.toLocaleString()}`,
      icon: MessageSquare,
    },
    {
      label: "AI users",
      value: `${t.ai_users.toLocaleString()} / ${t.users.toLocaleString()}`,
      icon: UserCheck,
    },
    {
      label: "Workflow enforced",
      value: `${t.workflow_projects.toLocaleString()} / ${t.projects.toLocaleString()}`,
      icon: WorkflowIcon,
    },
  ];
});

// --- Charts ---------------------------------------------------------------

const trendCharts = computed(() => {
  const s = stats.value?.series;
  return [
    { key: "tasks", title: "Tasks created", color: "var(--viz-1)", data: s?.tasks ?? [] },
    { key: "subtasks", title: "Subtasks created", color: "var(--viz-1)", data: s?.subtasks ?? [] },
    { key: "comments", title: "Comments created", color: "var(--viz-1)", data: s?.comments ?? [] },
    { key: "attachments", title: "Attachments created", color: "var(--viz-1)", data: s?.attachments ?? [] },
    { key: "pages", title: "Pages created", color: "var(--viz-1)", data: s?.pages ?? [] },
    { key: "cycles", title: "Cycles created", color: "var(--viz-1)", data: s?.cycles ?? [] },
    { key: "modules", title: "Modules created", color: "var(--viz-1)", data: s?.modules ?? [] },
  ];
});

// Views-created series, split by visibility.
const viewsTrendSeries = [
  { key: "private", label: "Private", color: "var(--viz-1)" },
  { key: "shared", label: "Shared", color: "var(--viz-2)" },
];

const projectRanks = computed<RankItem[]>(() =>
  (stats.value?.top_projects ?? []).map((p) => ({ key: p.project_key, prefix: p.project_key, label: p.name, value: p.task_count })),
);
const workspaceRanks = computed<RankItem[]>(() =>
  (stats.value?.projects_per_workspace ?? []).map((w) => ({ key: w.workspace_key, prefix: w.workspace_key, label: w.name, value: w.project_count })),
);

const viewsSeries = computed(() => stats.value?.series.views ?? []);

const activityTrendSeries = [
  { key: "human", label: "Human", color: "var(--viz-1)" },
  { key: "agent", label: "Agent", color: "var(--viz-2)" },
  { key: "system", label: "System", color: "var(--viz-3)" },
];

const activitySeries = computed(() => stats.value?.series.activity ?? []);

const aiUserSeries = [
  { key: "human", label: "Human", color: "var(--viz-1)" },
  { key: "assistant", label: "Assistant", color: "var(--viz-2)" },
  { key: "mcp", label: "MCP", color: "var(--viz-3)" },
  { key: "pat", label: "PAT", color: "var(--viz-4)" },
];

const aiUserSorts: SplitRankSort[] = [
  { value: "ai", label: "AI", keys: ["assistant", "mcp", "pat"], emptyText: "No AI activity in this range" },
  { value: "human", label: "Human", keys: ["human"], emptyText: "No human activity in this range" },
  { value: "assistant", label: "Assistant", keys: ["assistant"], emptyText: "No assistant activity in this range" },
  { value: "mcp", label: "MCP", keys: ["mcp"], emptyText: "No MCP activity in this range" },
  { value: "pat", label: "PAT", keys: ["pat"], emptyText: "No PAT activity in this range" },
];

const aiUserRanks = computed<SplitRankItem[]>(() =>
  (stats.value?.top_users ?? []).map((u) => ({
    key: u.username,
    label: `${u.first_name} ${u.last_name}`.trim() || u.username,
    prefix: u.username,
    values: { human: u.human, assistant: u.assistant, mcp: u.mcp, pat: u.pat },
  })),
);

const aiTrendSeries = [
  { key: "web", label: "Web", color: "var(--viz-1)" },
  { key: "mattermost", label: "Mattermost", color: "var(--viz-2)" },
];

const aiSeries = computed(() => stats.value?.series.ai_conversations ?? []);

const stateBars = computed<StatsBar[]>(() =>
  (stats.value?.tasks_by_state ?? []).map((s) => ({
    label: titleCase(s.label),
    count: s.count,
    fill: "var(--viz-1)",
  }))
);

const priorityBars = computed<StatsBar[]>(() =>
  (stats.value?.tasks_by_priority ?? []).map((p) => ({
    label: p.label,
    count: p.count,
    fill: "var(--viz-1)",
  }))
);
</script>

<template>
  <AdminPage title="Stats" description="System-wide metrics and activity trends.">
    <template #actions>
      <StatsRangePicker v-model:from="fromDate" v-model:to="toDate" />
    </template>

    <!-- Loading -->
    <div v-if="loading && !stats" class="flex items-center justify-center py-24">
      <Loader2 class="size-6 animate-spin text-muted-foreground" />
    </div>

    <template v-else-if="stats">
      <!-- Totals -->
      <div class="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-5">
        <div v-for="card in totalCards" :key="card.label" class="rounded-lg border bg-card px-3.5 py-3">
          <div class="flex items-center justify-between gap-2">
            <p class="truncate text-xs text-muted-foreground" :title="card.label">{{ card.label }}</p>
            <component :is="card.icon" class="size-3.5 shrink-0 text-muted-foreground" />
          </div>
          <p class="mt-1 text-xl font-semibold tabular-nums tracking-tight">{{ card.value }}</p>
        </div>
      </div>

      <!-- Trends -->
      <div class="mt-10">
        <div class="mb-3">
          <h2 class="text-base font-semibold">Activity trends</h2>
          <p class="text-sm text-muted-foreground">
            Items created per day · {{ rangeLabel }}
          </p>
        </div>

        <div class="grid gap-3 lg:grid-cols-3">
          <StatsTrendChart
            v-for="(chart, i) in trendCharts"
            :key="chart.key"
            :title="chart.title"
            :series="[{ key: 'count', label: 'Created', color: chart.color }]"
            :data="chart.data"
            :style="{ order: i < 2 ? i + 1 : i < 3 ? i + 2 : i + 3 }"
          />

          <!-- Views created, split by visibility (placed as the third trend) -->
          <StatsTrendChart
            title="Views created"
            additive
            :series="viewsTrendSeries"
            :data="viewsSeries"
            empty-text="No views yet"
            :style="{ order: 3 }"
          />

          <StatsTrendChart
            title="Activity created"
            additive
            :series="activityTrendSeries"
            :data="activitySeries"
            :style="{ order: 5 }"
          />

          <StatsTrendChart
            title="AI conversations"
            additive
            :series="aiTrendSeries"
            :data="aiSeries"
            empty-text="No AI conversations yet"
            :style="{ order: trendCharts.length + 3 }"
          />
        </div>
      </div>

      <!-- Top users -->
      <div class="mt-10">
        <div class="mb-3">
          <h2 class="text-base font-semibold">Top users</h2>
          <p class="text-sm text-muted-foreground">
            Most active users, ranked by AI or human activity · {{ rangeLabel }}
          </p>
        </div>

        <StatsSplitRankList
          title="Activity by user"
          :series="aiUserSeries"
          :sorts="aiUserSorts"
          :limit="10"
          :items="aiUserRanks"
        />
      </div>

      <!-- Breakdowns -->
      <div class="mt-10">
        <div class="mb-3">
          <h2 class="text-base font-semibold">Task breakdowns</h2>
          <p class="text-sm text-muted-foreground">
            Distribution of top-level tasks by state and priority
          </p>
        </div>

        <div class="grid gap-3 lg:grid-cols-2">
          <StatsBarChart title="By state" :bars="stateBars" empty-text="No tasks yet" />
          <StatsBarChart title="By priority" :bars="priorityBars" empty-text="No tasks yet" />
        </div>
      </div>

      <!-- Projects -->
      <div class="mt-10">
        <div class="mb-3">
          <h2 class="text-base font-semibold">Projects</h2>
          <p class="text-sm text-muted-foreground">
            Most active projects and distribution across workspaces
          </p>
        </div>

        <div class="grid gap-3 lg:grid-cols-2">
          <StatsRankList
            title="Top projects by tasks"
            note="Top 10"
            :items="projectRanks"
            placeholder="Search projects..."
            empty-text="No projects yet"
          />
          <StatsRankList
            title="Projects per workspace"
            :items="workspaceRanks"
            placeholder="Search workspaces..."
            empty-text="No workspaces yet"
          />
        </div>
      </div>
    </template>
  </AdminPage>
</template>
