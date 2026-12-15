<script setup lang="ts">
import { Link as LinkIcon, Loader2, Plus, X } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { TaskLink } from "~/types";

const props = defineProps<{
  projectKey: string;
  taskNum: number;
  canEdit: boolean;
}>();

const emit = defineEmits<{ changed: [] }>();

const { listTaskLinks, addTaskLink, removeTaskLink } = useGit();

const links = ref<TaskLink[]>([]);
const loaded = ref(false);
const open = ref(false);
const url = ref("");
const title = ref("");
const saving = ref(false);
const removing = ref<string | null>(null);

async function load() {
  const result = await listTaskLinks(props.projectKey, props.taskNum);
  if (result.success && result.data) links.value = result.data;
  loaded.value = true;
}

watch(() => [props.projectKey, props.taskNum], load, { immediate: true });

function host(raw: string): string {
  try {
    return new URL(raw).host;
  } catch {
    return raw;
  }
}

function label(link: TaskLink): string {
  if (link.title) return link.title;
  if (link.pull_request) return `${link.pull_request.repo}#${link.pull_request.number}`;
  return host(link.url);
}

async function add() {
  saving.value = true;
  const result = await addTaskLink(props.projectKey, props.taskNum, url.value.trim(), title.value.trim());
  saving.value = false;
  if (!result.success) {
    toast.error(result.error || "Failed to add link");
    return;
  }
  url.value = "";
  title.value = "";
  open.value = false;
  await load();
  emit("changed");
}

async function remove(link: TaskLink) {
  removing.value = link.id;
  const result = await removeTaskLink(props.projectKey, props.taskNum, link.id);
  removing.value = null;
  if (!result.success) {
    toast.error(result.error || "Failed to remove link");
    return;
  }
  links.value = links.value.filter((l) => l.id !== link.id);
  emit("changed");
}
</script>

<template>
  <div class="space-y-2">
    <div class="flex items-center justify-between gap-2">
      <p class="text-xs text-muted-foreground">Links</p>
      <Popover v-if="canEdit" v-model:open="open">
        <PopoverTrigger as-child>
          <Button variant="ghost" size="icon" class="size-6" aria-label="Add link">
            <Plus class="size-3.5" />
          </Button>
        </PopoverTrigger>
        <PopoverContent class="w-72" align="end">
          <form class="space-y-2" @submit.prevent="add">
            <Input v-model="url" type="url" placeholder="https://…" required autofocus />
            <Input v-model="title" placeholder="Title (optional)" maxlength="255" />
            <div class="flex justify-end">
              <Button type="submit" size="sm" :disabled="saving || !url.trim()">
                <Loader2 v-if="saving" class="mr-1.5 size-3.5 animate-spin" />
                Add link
              </Button>
            </div>
          </form>
        </PopoverContent>
      </Popover>
    </div>

    <ul v-if="links.length" class="space-y-1.5">
      <li v-for="link in links" :key="link.id" class="group flex items-start gap-2 text-sm">
        <PullRequestStateIcon v-if="link.pull_request" :state="link.pull_request.state" class="mt-0.5" />
        <LinkIcon v-else class="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
        <a
          :href="link.url"
          target="_blank"
          rel="noopener noreferrer"
          class="min-w-0 flex-1"
          :title="link.url"
        >
          <span class="block truncate hover:underline">{{ label(link) }}</span>
          <span v-if="link.title || link.pull_request" class="block truncate text-xs text-muted-foreground">
            {{ link.pull_request && link.title ? `${link.pull_request.repo}#${link.pull_request.number}` : host(link.url) }}
          </span>
        </a>
        <Button
          v-if="canEdit"
          variant="ghost"
          size="icon"
          class="size-6 shrink-0 opacity-100 md:opacity-0 md:group-hover:opacity-100 md:focus-visible:opacity-100"
          :disabled="removing === link.id"
          aria-label="Remove link"
          @click="remove(link)"
        >
          <X class="size-3.5" />
        </Button>
      </li>
    </ul>
    <p v-else-if="loaded" class="text-sm text-muted-foreground">No links</p>
  </div>
</template>
