<script setup lang="ts">
import { Download, ExternalLink, Loader2 } from "lucide-vue-next";
import { renderMarkdown } from "~/utils/markdown";

const props = defineProps<{
  open: boolean;
}>();

const emit = defineEmits<{
  "update:open": [value: boolean];
}>();

const { currentVersion, update, releases, loaded, loading, error, updatePending, load, dismissUpdate } = useReleases();

const normalize = (v: string) => v.trim().replace(/^v/i, "");

function changelogHTML(markdown: string, releaseUrl: string): string {
  const repo = releaseUrl.includes("/releases/") ? releaseUrl.split("/releases/")[0] : "";
  const linked = markdown.replace(/\b([0-9a-f]{40})\b/g, (sha) => {
    const short = `<tt>${sha.slice(0, 7)}</tt>`;
    return repo ? `<a href="${repo}/commit/${sha}" target="_blank" rel="noopener noreferrer">${short}</a>` : short;
  });
  return renderMarkdown(linked);
}

function formatDate(s: string): string {
  const d = new Date(s);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleDateString("en-US", { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" });
}

watch(
  () => props.open,
  (open) => {
    if (open && (!loaded.value || error.value)) load();
  }
);
</script>

<template>
  <Dialog :open="open" @update:open="(v: boolean) => emit('update:open', v)">
    <DialogContent class="flex max-h-[85vh] flex-col gap-0 p-0 sm:max-w-2xl">
      <DialogHeader class="border-b px-6 py-4">
        <DialogTitle>What's new</DialogTitle>
        <DialogDescription>
          Release notes.
          <template v-if="currentVersion">
            This instance is running <span class="font-mono">{{ currentVersion }}</span>.
          </template>
        </DialogDescription>
      </DialogHeader>

      <div
        v-if="update && updatePending"
        class="flex flex-col gap-3 border-b bg-muted/40 px-6 py-4 sm:flex-row sm:items-center"
      >
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium">Bureaucat {{ update.version }} is available</p>
          <p class="text-xs text-muted-foreground">You're on {{ currentVersion }}. Here's what changed since then.</p>
        </div>
        <div class="flex shrink-0 items-center gap-2">
          <Button variant="ghost" size="sm" @click="dismissUpdate">Dismiss</Button>
          <Button size="sm" as-child>
            <a :href="update.url" target="_blank" rel="noopener noreferrer">
              <Download class="size-4" />
              Download
            </a>
          </Button>
        </div>
      </div>

      <div class="min-h-0 flex-1 overflow-y-auto px-6 py-4">
        <div v-if="loading && !loaded" class="flex justify-center py-10">
          <Loader2 class="size-5 animate-spin text-muted-foreground" />
        </div>

        <div v-else-if="error && !loaded" class="py-10 text-center text-sm text-muted-foreground">
          Couldn't load releases.
          <button type="button" class="font-medium underline underline-offset-2 hover:text-foreground" @click="load">
            Retry
          </button>
        </div>

        <p v-else-if="!releases.length" class="py-10 text-center text-sm text-muted-foreground">
          No releases found.
        </p>

        <div v-else class="divide-y">
          <article v-for="r in releases" :key="r.version" class="py-5 first:pt-0 last:pb-0">
            <div class="flex flex-wrap items-center gap-2">
              <a
                :href="r.url"
                target="_blank"
                rel="noopener noreferrer"
                class="group inline-flex items-center gap-1 font-semibold hover:underline"
              >
                {{ r.version }}
                <ExternalLink class="size-3.5 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100" />
              </a>
              <Badge
                v-if="currentVersion && normalize(r.version) === normalize(currentVersion)"
                variant="secondary"
              >
                Installed
              </Badge>
              <span class="ml-auto text-xs text-muted-foreground">{{ formatDate(r.date) }}</span>
            </div>
            <div
              v-if="r.changelog"
              class="prose mt-2 max-w-none break-words text-sm text-muted-foreground"
              v-html="changelogHTML(r.changelog, r.url)"
            />
          </article>
        </div>
      </div>
    </DialogContent>
  </Dialog>
</template>
