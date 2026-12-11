<script setup lang="ts">
import { ArrowUpRight, BookOpen, Bug, CheckCircle2, CircleArrowUp, Github, Globe, Lightbulb } from "lucide-vue-next";

const { enabled, currentVersion, update, loaded, load } = useReleases();
const showReleases = ref(false);

const REPO = "https://github.com/bureaucatorg/bureaucat";

const links = [
  { label: "Website", href: "https://www.bureaucat.org", icon: Globe },
  { label: "Source code", href: REPO, icon: Github },
  { label: "API docs", href: "/docs", icon: BookOpen },
  { label: "Report an issue", href: `${REPO}/issues/new?template=bug_report.yml`, icon: Bug },
  { label: "Suggest a feature", href: `${REPO}/issues/new?template=feature_request.yml`, icon: Lightbulb },
];

const isExternal = (href: string) => href.startsWith("http");

onMounted(() => {
  if (!loaded.value) load();
});
</script>

<template>
  <AdminSection title="Bureaucat" description="Open-source approval workflows and project tracking.">
    <dl class="grid gap-px overflow-hidden rounded-md border bg-border text-sm sm:grid-cols-2">
      <div class="bg-card px-3 py-2">
        <dt class="text-xs text-muted-foreground">Version</dt>
        <dd class="font-mono font-medium">{{ currentVersion || "unknown" }}</dd>
      </div>
      <div class="bg-card px-3 py-2">
        <dt class="text-xs text-muted-foreground">Updates</dt>
        <dd v-if="!enabled" class="text-muted-foreground">Update checks are off</dd>
        <dd v-else-if="update" class="flex items-center gap-1.5 font-medium">
          <CircleArrowUp class="size-3.5 text-amber-500" />
          {{ update.version }} available
        </dd>
        <dd v-else-if="loaded" class="flex items-center gap-1.5 font-medium">
          <CheckCircle2 class="size-3.5 text-emerald-500" />
          Up to date
        </dd>
        <dd v-else class="text-muted-foreground">Checking…</dd>
      </div>
    </dl>

    <div class="flex flex-wrap gap-2">
      <Button v-for="link in links" :key="link.href" as-child variant="outline" size="sm">
        <a
          :href="link.href"
          :target="isExternal(link.href) ? '_blank' : undefined"
          :rel="isExternal(link.href) ? 'noopener noreferrer' : undefined"
        >
          <component :is="link.icon" class="size-4" />
          {{ link.label }}
          <ArrowUpRight v-if="isExternal(link.href)" class="size-3 text-muted-foreground" />
        </a>
      </Button>
    </div>

    <template #hint>
      Licensed under the
      <a
        :href="`${REPO}/blob/main/LICENSE`"
        target="_blank"
        rel="noopener noreferrer"
        class="underline underline-offset-2 hover:text-foreground"
      >GNU AGPL v3</a>.
    </template>
    <template v-if="enabled" #footer>
      <Button size="sm" variant="outline" @click="showReleases = true">What's new</Button>
    </template>
  </AdminSection>

  <ReleasesDialog v-if="enabled" v-model:open="showReleases" />
</template>
