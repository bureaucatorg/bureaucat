<script setup lang="ts">
import { useEditor, EditorContent, Extension } from "@tiptap/vue-3";
import StarterKit from "@tiptap/starter-kit";
import Link from "@tiptap/extension-link";
import { Table } from "@tiptap/extension-table";
import { TableRow } from "@tiptap/extension-table-row";
import { TableHeader } from "@tiptap/extension-table-header";
import { TableCell } from "@tiptap/extension-table-cell";
import { Image } from "@tiptap/extension-image";
import { TaskList, TaskItem } from "@tiptap/extension-list";
import type { Editor } from "@tiptap/vue-3";

// Files a parent uploader returns so we can embed them in the document.
export interface EditorUpload {
  url: string;
  filename: string;
  mimeType: string;
}
import type { ProjectMember } from "~/types";
import { mdToHtml } from "~/utils/markdown";
import { pastedFiles } from "~/utils/clipboard";
import {
  Bold,
  Italic,
  Strikethrough,
  Code,
  Heading1,
  Heading2,
  Heading3,
  List,
  ListOrdered,
  ListTodo,
  Quote,
  CodeSquare,
  Minus,
  Undo,
  Redo,
  Paperclip,
  Loader2,
  Table as TableIcon,
} from "lucide-vue-next";

const props = defineProps<{
  modelValue: string;
  disabled?: boolean;
  uploading?: boolean;
  compact?: boolean;
  // Removes the box border/background and left padding so the editor reads as a
  // seamless document surface (used by full-page docs like project Pages).
  borderless?: boolean;
  // When provided, dropped/pasted/picked files are uploaded via this callback
  // and embedded inline in the document (images as <img>, others as links).
  // When absent, files are emitted via `files-dropped` for the parent to handle
  // as a separate attachment list (tasks/comments behaviour).
  uploadHandler?: (files: File[]) => Promise<EditorUpload[]>;
  members?: ProjectMember[];
  // When set, focuses on mount with the caret after this many non-whitespace characters.
  focusOffset?: number;
}>();

const emit = defineEmits<{
  "update:modelValue": [value: string];
  "files-dropped": [files: File[]];
  // The initial content as the editor normalizes it, for spotting real edits.
  ready: [html: string];
}>();

const fileInputRef = ref<HTMLInputElement | null>(null);
const wrapperRef = ref<HTMLElement | null>(null);

// --- @mention state ---
const showMentions = ref(false);
const mentionQuery = ref("");
const mentionFrom = ref(0); // ProseMirror position of the "@"
const mentionTo = ref(0); // ProseMirror position just after the query
const mentionCoords = ref<{ top: number; left: number }>({ top: 0, left: 0 });
const highlightedMentionIndex = ref(0);

const filteredMembers = computed(() => {
  const list = props.members ?? [];
  if (!list.length) return [];
  const q = mentionQuery.value.toLowerCase();
  if (!q) return list;
  return list.filter(
    (m) =>
      m.first_name.toLowerCase().includes(q) ||
      m.last_name.toLowerCase().includes(q) ||
      m.username.toLowerCase().includes(q)
  );
});

function updateMentionState(editorInstance: Editor) {
  if (!props.members?.length) {
    showMentions.value = false;
    return;
  }
  const { from, empty } = editorInstance.state.selection;
  if (!empty) {
    showMentions.value = false;
    return;
  }
  // Look back up to 50 chars from cursor to find an in-progress "@query".
  const lookback = 50;
  const start = Math.max(0, from - lookback);
  const before = editorInstance.state.doc.textBetween(start, from, "\n", "\n");
  const match = before.match(/(?:^|\s)@([\p{L}\p{N}_.-]{0,30})$/u);
  if (!match) {
    showMentions.value = false;
    return;
  }
  const query = match[1] ?? "";
  // Compute ProseMirror pos of the "@" — account for whether match started with whitespace.
  const matchedLen = match[0].length;
  const leadingWs = match[0].startsWith("@") ? 0 : 1;
  const atDocPos = from - (matchedLen - leadingWs);
  mentionFrom.value = atDocPos;
  mentionTo.value = from;
  mentionQuery.value = query;
  highlightedMentionIndex.value = 0;
  showMentions.value = true;

  // Position the popup just below the "@".
  try {
    const coords = editorInstance.view.coordsAtPos(atDocPos);
    const wrap = wrapperRef.value?.getBoundingClientRect();
    if (wrap) {
      mentionCoords.value = {
        top: coords.bottom - wrap.top + 4,
        left: coords.left - wrap.left,
      };
    }
  } catch {
    // ignore coord errors (can happen mid-transaction)
  }
}

function insertMention(member: ProjectMember) {
  const ed = editor.value;
  if (!ed) return;
  const displayName = `${member.first_name} ${member.last_name}`;
  ed.chain()
    .focus()
    .deleteRange({ from: mentionFrom.value, to: mentionTo.value })
    .insertContent([
      {
        type: "text",
        text: `@${displayName}`,
        marks: [
          {
            type: "link",
            attrs: { href: `/profile/${member.user_id}` },
          },
        ],
      },
      { type: "text", text: " " },
    ])
    .run();
  showMentions.value = false;
}

function handleMentionKeydown(event: KeyboardEvent): boolean {
  if (!showMentions.value || filteredMembers.value.length === 0) return false;
  if (event.key === "ArrowDown") {
    event.preventDefault();
    highlightedMentionIndex.value =
      (highlightedMentionIndex.value + 1) % filteredMembers.value.length;
    return true;
  }
  if (event.key === "ArrowUp") {
    event.preventDefault();
    highlightedMentionIndex.value =
      (highlightedMentionIndex.value - 1 + filteredMembers.value.length) %
      filteredMembers.value.length;
    return true;
  }
  if (event.key === "Enter" || event.key === "Tab") {
    event.preventDefault();
    const m = filteredMembers.value[highlightedMentionIndex.value];
    if (m) insertMention(m);
    return true;
  }
  if (event.key === "Escape") {
    event.preventDefault();
    showMentions.value = false;
    return true;
  }
  return false;
}

const codeFenceRegex = /^(?:```|~~~)([a-z]+)?$/;

// StarterKit's code-block input rule only fires on a trailing space, since
// input rules never run on Enter. This adds the Enter path, keeping the
// optional language (```js + Enter) working the same way.
const CodeFenceOnEnter = Extension.create({
  name: "codeFenceOnEnter",
  priority: 1000,
  addKeyboardShortcuts() {
    const convertFence = () => {
      const { state } = this.editor;
      const { $from, empty } = state.selection;
      if (!empty || !$from.parent.isTextblock || $from.parent.type.spec.code) {
        return false;
      }
      const text = $from.parent.textContent;
      if ($from.parentOffset !== text.length) return false;
      const match = text.match(codeFenceRegex);
      if (!match || !state.schema.nodes.codeBlock) return false;
      return this.editor
        .chain()
        .deleteRange({ from: $from.start(), to: $from.end() })
        .setNode("codeBlock", { language: match[1] ?? null })
        .run();
    };
    return {
      Enter: convertFence,
      "Shift-Enter": convertFence,
    };
  },
});

const extensions = [
  CodeFenceOnEnter,
  StarterKit.configure({
    heading: { levels: [1, 2, 3] },
    // Disable the drop cursor — drops are handled as file attachments, so the
    // ProseMirror insertion-point line would otherwise show as stray noise.
    dropcursor: false,
  }),
  Link.configure({
    openOnClick: false,
    autolink: false,
    HTMLAttributes: {
      class: "text-primary underline underline-offset-2",
    },
  }),
  TaskList,
  TaskItem.configure({ nested: true }),
  Table.configure({ resizable: true }),
  TableRow,
  TableHeader,
  TableCell,
];

if (props.uploadHandler) {
  extensions.push(
    Image.configure({ HTMLAttributes: { class: "rounded-md" } })
  );
}

const internalUploading = ref(false);
const busyUploading = computed(() => props.uploading || internalUploading.value);

// Route files either to the inline uploader (embed in the document) or, when no
// uploader is configured, up to the parent via `files-dropped`.
async function handleFiles(files: File[]) {
  if (!files.length) return;
  if (!props.uploadHandler) {
    emit("files-dropped", files);
    return;
  }
  internalUploading.value = true;
  try {
    const uploaded = await props.uploadHandler(files);
    const ed = editor.value;
    if (!ed) return;
    for (const u of uploaded) {
      if (u.mimeType.startsWith("image/")) {
        ed.chain().focus().setImage({ src: u.url, alt: u.filename }).run();
      } else {
        ed.chain()
          .focus()
          .insertContent([
            {
              type: "text",
              text: u.filename,
              marks: [{ type: "link", attrs: { href: u.url } }],
            },
            { type: "text", text: " " },
          ])
          .run();
      }
    }
  } finally {
    internalUploading.value = false;
  }
}

// Heuristic: does this pasted plain text contain markdown block/inline syntax
// worth parsing? Kept intentionally conservative so ordinary prose pastes fall
// through to ProseMirror's default handling and only real markdown is converted.
function looksLikeMarkdown(text: string): boolean {
  return (
    /(^|\n)\s*```/.test(text) || // fenced code block
    /(^|\n)\s*~~~/.test(text) || // fenced code block (tildes)
    /(^|\n)#{1,6}\s/.test(text) || // heading
    /(^|\n)\s*([-*+]|\d+\.)\s/.test(text) || // list item
    /(^|\n)\s*>\s/.test(text) || // blockquote
    /\[[^\]]+\]\([^)]+\)/.test(text) || // link
    /(\*\*|__)[^*_]+(\*\*|__)/.test(text) || // bold
    /`[^`\n]+`/.test(text) // inline code
  );
}

function positionAtOffset(ed: Editor, offset: number): number | "start" {
  let remaining = offset;
  let position: number | "start" = "start";
  let found = false;
  ed.state.doc.descendants((node, pos) => {
    if (found) return false;
    const text = node.text ?? "";
    for (let i = 0; i < text.length && !found; i++) {
      if (remaining > 0 && /\S/.test(text.charAt(i))) remaining--;
      if (remaining === 0) {
        position = pos + (offset === 0 ? i : i + 1);
        found = true;
      }
    }
    return !found;
  });
  return position;
}

const editor = useEditor({
  content: props.modelValue,
  editable: !props.disabled,
  extensions,
  editorProps: {
    attributes: {
      class: `prose prose-sm max-w-none dark:prose-invert focus:outline-none py-2 ${props.borderless ? "px-0" : "px-3"} ${props.compact ? "min-h-[72px]" : "min-h-[200px]"}`,
    },
    handleKeyDown: (_view, event) => {
      return handleMentionKeydown(event);
    },
    handleDrop: (_view, event, _slice, moved) => {
      if (moved || !event.dataTransfer?.files.length) return false;
      event.preventDefault();
      // Stop the native event from bubbling to a wrapping FileDropZone, which
      // would otherwise emit the same files a second time (double upload).
      event.stopPropagation();
      handleFiles(Array.from(event.dataTransfer.files));
      return true;
    },
    handlePaste: (_view, event) => {
      const files = pastedFiles(event.clipboardData);
      if (files.length > 0) {
        event.preventDefault();
        // Stop bubbling to a wrapping paste handler that would re-emit the files.
        event.stopPropagation();
        handleFiles(files);
        return true;
      }
      // ProseMirror's input rules (``` -> code block, # -> heading, etc.) only
      // fire on typing, never on paste, so pasted markdown otherwise stays
      // literal. When the pasted plain text looks like markdown we parse it and
      // insert the resulting rich content. We check the plain-text flavour even
      // if the clipboard also carries text/html (browsers usually provide both),
      // but only take over when markdown markers are actually present — plain
      // rich-HTML pastes still fall through to ProseMirror's default handling.
      const text = event.clipboardData?.getData("text/plain");
      if (!text || !looksLikeMarkdown(text)) return false;
      const ed = editor.value;
      if (!ed) return false;
      event.preventDefault();
      ed.chain().focus().insertContent(mdToHtml(text)).run();
      return true;
    },
  },
  onCreate: ({ editor }) => {
    if (props.focusOffset !== undefined) {
      editor.commands.focus(positionAtOffset(editor, props.focusOffset));
    }
    emit("ready", editor.getHTML());
  },
  onUpdate: ({ editor }) => {
    emit("update:modelValue", editor.getHTML());
    updateMentionState(editor);
  },
  onSelectionUpdate: ({ editor }) => {
    updateMentionState(editor);
  },
  onBlur: () => {
    // Delay so button mousedown can fire first.
    setTimeout(() => {
      showMentions.value = false;
    }, 150);
  },
});

watch(
  () => props.disabled,
  (val) => {
    editor.value?.setEditable(!val);
  }
);

// Sync external modelValue changes (e.g., parent resetting content after submit)
// into the editor. Skip when the value already matches to avoid ping-pong with onUpdate.
watch(
  () => props.modelValue,
  (val) => {
    if (!editor.value) return;
    if (editor.value.getHTML() === val) return;
    editor.value.commands.setContent(val || "", false);
  }
);

onBeforeUnmount(() => {
  editor.value?.destroy();
});

function isActive(name: string, attrs?: Record<string, unknown>) {
  return editor.value?.isActive(name, attrs) ?? false;
}

function openFilePicker() {
  fileInputRef.value?.click();
}

function handleFileInput(e: Event) {
  const input = e.target as HTMLInputElement;
  if (input.files?.length) {
    handleFiles(Array.from(input.files));
  }
  input.value = "";
}
</script>

<template>
  <div
    ref="wrapperRef"
    class="tiptap-editor relative"
    :class="borderless ? '' : 'rounded-md border border-input bg-background'"
  >
    <!-- Toolbar -->
    <div
      v-if="editor"
      class="flex flex-wrap items-center gap-0.5 py-1"
      :class="borderless ? 'justify-center px-0' : 'border-b border-input px-1.5'"
    >
      <button
        type="button"
        tabindex="-1"
        aria-label="Bold"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('bold') }"
        @click="editor!.chain().focus().toggleBold().run()"
      >
        <Bold class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        aria-label="Italic"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('italic') }"
        @click="editor!.chain().focus().toggleItalic().run()"
      >
        <Italic class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        aria-label="Strikethrough"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('strike') }"
        @click="editor!.chain().focus().toggleStrike().run()"
      >
        <Strikethrough class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        aria-label="Inline code"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('code') }"
        @click="editor!.chain().focus().toggleCode().run()"
      >
        <Code class="size-3.5" />
      </button>

      <div class="mx-1 h-4 w-px bg-border" role="separator" />

      <button
        type="button"
        tabindex="-1"
        aria-label="Heading 1"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('heading', { level: 1 }) }"
        @click="editor!.chain().focus().toggleHeading({ level: 1 }).run()"
      >
        <Heading1 class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        aria-label="Heading 2"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('heading', { level: 2 }) }"
        @click="editor!.chain().focus().toggleHeading({ level: 2 }).run()"
      >
        <Heading2 class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        aria-label="Heading 3"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('heading', { level: 3 }) }"
        @click="editor!.chain().focus().toggleHeading({ level: 3 }).run()"
      >
        <Heading3 class="size-3.5" />
      </button>

      <div class="mx-1 h-4 w-px bg-border" role="separator" />

      <button
        type="button"
        tabindex="-1"
        aria-label="Bullet list"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('bulletList') }"
        @click="editor!.chain().focus().toggleBulletList().run()"
      >
        <List class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        aria-label="Ordered list"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('orderedList') }"
        @click="editor!.chain().focus().toggleOrderedList().run()"
      >
        <ListOrdered class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        aria-label="Checklist"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('taskList') }"
        @click="editor!.chain().focus().toggleTaskList().run()"
      >
        <ListTodo class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        aria-label="Blockquote"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('blockquote') }"
        @click="editor!.chain().focus().toggleBlockquote().run()"
      >
        <Quote class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        aria-label="Code block"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :class="{ 'bg-muted text-foreground': isActive('codeBlock') }"
        @click="editor!.chain().focus().toggleCodeBlock().run()"
      >
        <CodeSquare class="size-3.5" />
      </button>

      <div class="mx-1 h-4 w-px bg-border" role="separator" />

      <button
        type="button"
        tabindex="-1"
        aria-label="Horizontal rule"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        @click="editor!.chain().focus().setHorizontalRule().run()"
      >
        <Minus class="size-3.5" />
      </button>

      <div class="mx-1 h-4 w-px bg-border" role="separator" />

      <DropdownMenu>
        <DropdownMenuTrigger as-child>
          <button
            type="button"
            tabindex="-1"
            aria-label="Table"
            class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
            :class="{ 'bg-muted text-foreground': isActive('table') }"
          >
            <TableIcon class="size-3.5" />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          <DropdownMenuItem
            @click="editor!.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()"
          >
            Insert table
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            :disabled="!isActive('table')"
            @click="editor!.chain().focus().addColumnAfter().run()"
          >
            Add column
          </DropdownMenuItem>
          <DropdownMenuItem
            :disabled="!isActive('table')"
            @click="editor!.chain().focus().deleteColumn().run()"
          >
            Delete column
          </DropdownMenuItem>
          <DropdownMenuItem
            :disabled="!isActive('table')"
            @click="editor!.chain().focus().addRowAfter().run()"
          >
            Add row
          </DropdownMenuItem>
          <DropdownMenuItem
            :disabled="!isActive('table')"
            @click="editor!.chain().focus().deleteRow().run()"
          >
            Delete row
          </DropdownMenuItem>
          <DropdownMenuItem
            :disabled="!isActive('table')"
            @click="editor!.chain().focus().toggleHeaderRow().run()"
          >
            Toggle header row
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            :disabled="!isActive('table')"
            class="text-destructive focus:text-destructive"
            @click="editor!.chain().focus().deleteTable().run()"
          >
            Delete table
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <div class="mx-1 h-4 w-px bg-border" role="separator" />

      <button
        type="button"
        tabindex="-1"
        aria-label="Attach file"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none"
        :disabled="busyUploading"
        @click="openFilePicker"
      >
        <Loader2 v-if="busyUploading" class="size-3.5 animate-spin" />
        <Paperclip v-else class="size-3.5" />
      </button>

      <div class="mx-1 h-4 w-px bg-border" role="separator" />

      <button
        type="button"
        tabindex="-1"
        aria-label="Undo"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none disabled:opacity-40"
        :disabled="!editor!.can().undo()"
        @click="editor!.chain().focus().undo().run()"
      >
        <Undo class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        aria-label="Redo"
        class="inline-flex size-7 items-center justify-center rounded-md hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 outline-none disabled:opacity-40"
        :disabled="!editor!.can().redo()"
        @click="editor!.chain().focus().redo().run()"
      >
        <Redo class="size-3.5" />
      </button>
    </div>

    <!-- Editor content -->
    <EditorContent :editor="editor" />

    <!-- Hidden file input -->
    <input
      ref="fileInputRef"
      type="file"
      multiple
      accept="*/*"
      class="hidden"
      @change="handleFileInput"
    />

    <!-- @mention dropdown -->
    <div
      v-if="showMentions && filteredMembers.length > 0"
      class="absolute z-50 w-60 rounded-md border bg-popover shadow-md"
      :style="{ top: `${mentionCoords.top}px`, left: `${mentionCoords.left}px` }"
    >
      <div class="max-h-48 overflow-y-auto py-1">
        <button
          v-for="(member, idx) in filteredMembers"
          :key="member.user_id"
          type="button"
          class="flex w-full items-center gap-2 px-3 py-1.5 text-sm transition-colors"
          :class="idx === highlightedMentionIndex ? 'bg-accent text-accent-foreground' : 'hover:bg-accent hover:text-accent-foreground'"
          @mousedown.prevent="insertMention(member)"
          @mouseenter="highlightedMentionIndex = idx"
        >
          <Avatar class="size-6">
            <AvatarFallback class="text-xs" :seed="member.user_id">
              {{ member.first_name[0] }}{{ member.last_name[0] }}
            </AvatarFallback>
          </Avatar>
          <span class="truncate">{{ member.first_name }} {{ member.last_name }}</span>
          <span class="ml-auto truncate text-xs text-muted-foreground">@{{ member.username }}</span>
        </button>
      </div>
    </div>
  </div>
</template>

<style>
.tiptap-editor .tiptap p.is-editor-empty:first-child::before {
  content: "Add a description...";
  float: left;
  color: var(--muted-foreground);
  pointer-events: none;
  height: 0;
}

/* Tables */
.tiptap-editor .tiptap table {
  border-collapse: collapse;
  margin: 0.5rem 0;
  table-layout: fixed;
  width: 100%;
  overflow: hidden;
}
.tiptap-editor .tiptap td,
.tiptap-editor .tiptap th {
  border: 1px solid var(--border);
  box-sizing: border-box;
  min-width: 1em;
  padding: 6px 8px;
  position: relative;
  vertical-align: top;
}
.tiptap-editor .tiptap th {
  background-color: var(--muted);
  font-weight: 600;
  text-align: left;
}
.tiptap-editor .tiptap .selectedCell::after {
  content: "";
  position: absolute;
  inset: 0;
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  pointer-events: none;
  z-index: 2;
}
.tiptap-editor .tiptap .column-resize-handle {
  position: absolute;
  top: 0;
  bottom: -2px;
  right: -1px;
  width: 3px;
  background-color: var(--primary);
  pointer-events: none;
}
.tiptap-editor .tiptap.resize-cursor {
  cursor: col-resize;
}
</style>
