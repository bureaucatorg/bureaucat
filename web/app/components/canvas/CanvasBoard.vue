<script setup lang="ts">
import { iconautIcons, type LinkIconSource } from "@inkspace/core";
import { Inkspace, type InkspaceInstance, type InkspaceOptions } from "@inkspace/vue";

const props = defineProps<{
  projectKey: string;
  pageNum: number;
  readOnly: boolean;
}>();

const emit = defineEmits<{ saved: [saved: boolean] }>();

const { user, getAuthHeader } = useAuth();
const { uploadFiles } = useFileAttach();
const colorMode = useColorMode();
const comments = useCanvasComments(props.projectKey, props.pageNum);

const themeName = computed(() => (colorMode.value === "dark" ? "dark" : "light"));

let instance: InkspaceInstance | null = null;
let cleanup: (() => void)[] = [];
let linkIcons: LinkIconSource | null = null;

async function loadLinkIcons() {
  try {
    const response = await fetch("/api/v1/settings/canvas", { headers: getAuthHeader() });
    if (!response.ok) return;
    const { link_icons_url: url }: { link_icons_url: string } = await response.json();
    if (url) linkIcons = iconautIcons(url);
  } catch {
    // Link cards work without icons.
  }
}

async function uploadFile(file: File): Promise<string> {
  const [uploaded] = await uploadFiles([file]);
  if (!uploaded) throw new Error("upload failed");
  return uploaded.url;
}

// Inkspace applies theme and readOnly live, and reads the rest once.
const options = computed<InkspaceOptions>(() => ({
  sync: { url: `/api/v1/projects/${props.projectKey}/pages/${props.pageNum}/canvas`, docId: "sync" },
  // The default key comes from docId, which is the same for every canvas.
  rememberView: `inkspace:view:${props.projectKey}/${props.pageNum}`,
  user: { id: user.value?.id, name: `${user.value?.first_name ?? ""} ${user.value?.last_name ?? ""}`.trim() },
  theme: themeName.value,
  readOnly: props.readOnly,
  comments: comments.adapter,
  pages: false,
  uploadFile,
  // Off unless CANVAS_LINK_ICONS is set: icons send the domains of hovered links to that service.
  linkIcons: (domain, opts) => linkIcons?.(domain, opts) ?? null,
  ui: { themeMenu: false },
}));

function disconnect() {
  cleanup.forEach((off) => off());
  cleanup = [];
  instance = null;
}

function onMount(mounted: InkspaceInstance) {
  disconnect();
  instance = mounted;
  cleanup.push(comments.connect(mounted));
  const provider = mounted.provider;
  if (!provider) return;
  emit("saved", provider.saved.peek());
  cleanup.push(provider.saved.subscribe((saved) => emit("saved", saved)));
}

function warnUnsaved(e: BeforeUnloadEvent) {
  if (instance?.provider && !instance.provider.saved.peek()) e.preventDefault();
}

// Resolves false when edits still aren't stored after a moment, e.g. while offline.
async function flush(): Promise<boolean> {
  const provider = instance?.provider;
  if (!provider || provider.saved.peek()) return true;
  await Promise.race([provider.whenSaved(), new Promise((resolve) => setTimeout(resolve, 2000))]);
  return provider.saved.peek();
}

onMounted(() => {
  window.addEventListener("beforeunload", warnUnsaved);
  loadLinkIcons();
});
onBeforeUnmount(() => {
  window.removeEventListener("beforeunload", warnUnsaved);
  disconnect();
});
onDataChanged(comments.refresh);

defineExpose({ flush });
</script>

<template>
  <Inkspace :options="options" @mount="onMount" />
</template>
