// Spreadsheet/office apps (WPS, Excel, LibreOffice) also put a rendered PNG of
// the selection on the clipboard; prefer their HTML when it carries real text.
export function pastedFiles(data: DataTransfer | null): File[] {
  const files = Array.from(data?.files || []);
  if (!files.length) return files;
  const html = data?.getData("text/html");
  if (!html) return files;
  const text = new DOMParser().parseFromString(html, "text/html").body.textContent ?? "";
  return text.trim() ? [] : files;
}
