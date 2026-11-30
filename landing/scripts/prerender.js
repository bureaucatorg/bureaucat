import { readFile, writeFile } from "node:fs/promises";
import { render, routes } from "../dist-ssr/entry-server.js";

const SITE = "https://www.bureaucat.org";
const dist = new URL("../dist/", import.meta.url);
const template = await readFile(new URL("index.html", dist), "utf8");
const marker = '<div id="app"></div>';
if (!template.includes(marker)) throw new Error(`prerender: ${marker} not found in dist/index.html`);

function replace(html, pattern, value) {
  if (!pattern.test(html)) throw new Error(`prerender: ${pattern} not found in dist/index.html`);
  return html.replace(pattern, value);
}

// Sub-pages drop the home-page JSON-LD and Markdown alternate, which describe "/" only.
function withHead(html, path, { title, description }) {
  const url = `${SITE}${path}`;
  html = replace(html, /<title>[^<]*<\/title>/, `<title>${title}</title>`);
  html = replace(html, /(<meta name="description" content=")[^"]*/, `$1${description}`);
  html = replace(html, /(<link rel="canonical" href=")[^"]*/, `$1${url}`);
  html = replace(html, /(<meta property="og:url" content=")[^"]*/, `$1${url}`);
  html = replace(html, /(<meta (?:property="og|name="twitter):title" content=")[^"]*/g, `$1${title}`);
  html = replace(html, /(<meta (?:property="og|name="twitter):description" content=")[^"]*/g, `$1${description}`);
  html = replace(html, /\s*<link rel="alternate" type="text\/markdown"[^>]*>/, "");
  return replace(html, /\s*<script type="application\/ld\+json">[\s\S]*?<\/script>/, "");
}

for (const [path, route] of Object.entries(routes)) {
  let html = template.replace(marker, `<div id="app">${await render(path)}</div>`);
  if (route.title) html = withHead(html, path, route);
  const file = path === "/" ? "index.html" : `${path.slice(1)}.html`;
  await writeFile(new URL(file, dist), html);
  console.log(`prerender: dist/${file}`);
}
