const INTERACTIVE = "a, button, input, label, select, summary, audio, video";

// Returns the text before the clicked point, or null when the click hit a link
// or control, or finished a text selection, and so shouldn't start an edit.
export function textBeforeClick(event: MouseEvent): string | null {
  if ((event.target as Element).closest(INTERACTIVE)) return null;
  const container = event.currentTarget as HTMLElement;
  const selection = window.getSelection();
  if (!selection?.anchorNode) return "";
  if (!selection.isCollapsed) return null;
  if (!container.contains(selection.anchorNode)) return "";

  const range = document.createRange();
  range.setStart(container, 0);
  range.setEnd(selection.anchorNode, selection.anchorOffset);
  return range.toString();
}
