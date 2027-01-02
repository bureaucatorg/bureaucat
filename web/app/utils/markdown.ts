import DOMPurify from "dompurify";
import { marked } from "marked";

const renderer = new marked.Renderer();
renderer.link = ({ href, title, text }) => {
  const titleAttr = title ? ` title="${title}"` : "";
  return `<a href="${href}"${titleAttr} target="_blank" rel="noopener noreferrer">${text}</a>`;
};
marked.setOptions({ breaks: true, gfm: true, renderer });

/**
 * Convert a description string to HTML for the Tiptap editor.
 *
 * Descriptions may be stored as HTML (produced by the Tiptap editor) or as
 * legacy markdown (older tasks/templates authored via plain textareas). HTML is
 * passed through untouched; anything else is parsed as markdown. The `<` guard
 * mirrors the check used in the task detail view.
 */
export function mdToHtml(value: string | null | undefined): string {
  const str = value ?? "";
  if (!str) return "";
  return str.startsWith("<") ? str : (marked(str) as string);
}

// "DEVOP-828" for a link to a task on this instance, null for anything else.
function taskLinkLabel(link: string): string | null {
  if (!URL.canParse(link)) return null;
  const url = new URL(link);
  if (url.origin !== window.location.origin) return null;
  const path = url.pathname.match(/^\/projects\/([\w-]+)\/tasks\/(\d+)\/?$/);
  const id = path ? `${path[1]}-${path[2]}` : url.searchParams.get("task");
  if (!id || !/^[\w-]+-\d+$/.test(id)) return null;
  return id.toUpperCase() + (url.hash.startsWith("#comment-") ? " (comment)" : "");
}

// Shows bare task URLs as their task ID. Links with their own text keep it.
function shortenTaskLinks(html: string): string {
  if (!html.includes(window.location.origin)) return html;
  const template = document.createElement("template");
  template.innerHTML = html;

  for (const a of template.content.querySelectorAll("a")) {
    const label = taskLinkLabel(a.getAttribute("href") ?? "");
    const text = a.textContent?.trim() ?? "";
    if (!label || (text !== label && taskLinkLabel(text) !== label)) continue;
    a.textContent = label;
    a.classList.add("task-link");
    a.removeAttribute("target");
  }

  // The editor doesn't link URLs as they are typed, so those are still plain text.
  const walker = document.createTreeWalker(template.content, NodeFilter.SHOW_TEXT);
  const texts: Text[] = [];
  while (walker.nextNode()) {
    const node = walker.currentNode as Text;
    if (!node.parentElement?.closest("a, code, pre")) texts.push(node);
  }
  for (const node of texts) {
    const parts = node.data.split(/(https?:\/\/[^\s<>"']*[^\s<>"'.,;:!?)\]])/);
    const nodes = parts.map((part) => {
      const label = taskLinkLabel(part);
      if (!label) return part;
      const a = document.createElement("a");
      a.href = part;
      a.className = "task-link";
      a.textContent = label;
      return a;
    });
    if (nodes.some((n) => typeof n !== "string")) node.replaceWith(...nodes);
  }
  return template.innerHTML;
}

// Every user-authored HTML string must pass through this before reaching v-html.
export function sanitizeHtml(html: string): string {
  return DOMPurify.sanitize(html, { ADD_ATTR: ["target"] });
}

export function renderRichText(value: string | null | undefined): string {
  return sanitizeHtml(shortenTaskLinks(mdToHtml(value)));
}

export function renderComment(value: string | null | undefined): string {
  return sanitizeHtml(shortenTaskLinks(marked(value ?? "") as string));
}

export function renderMarkdown(value: string | null | undefined): string {
  return sanitizeHtml(marked(value ?? "") as string);
}

const ASSISTANT_FORBID_TAGS = ["img", "picture", "source", "video", "audio", "track", "iframe", "object", "embed", "svg", "math", "style", "link", "meta", "form", "input", "button"];

// Assistant replies can echo text planted by other users, so nothing may load remote
// resources or link off-site: media is dropped and only same-app links stay clickable.
export function renderAssistantMarkdown(value: string | null | undefined): string {
  const html = DOMPurify.sanitize(marked(value ?? "") as string, {
    FORBID_TAGS: ASSISTANT_FORBID_TAGS,
    FORBID_ATTR: ["style", "srcset", "background", "poster", "action", "formaction"],
  });
  const template = document.createElement("template");
  template.innerHTML = html;
  for (const a of template.content.querySelectorAll("a")) {
    const href = a.getAttribute("href") ?? "";
    if (/^\/(?![/\\])/.test(href)) {
      a.removeAttribute("target");
      a.removeAttribute("rel");
    } else {
      a.replaceWith(document.createTextNode(a.textContent ?? ""));
    }
  }
  return template.innerHTML;
}
