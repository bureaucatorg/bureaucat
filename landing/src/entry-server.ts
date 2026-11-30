import { createSSRApp } from "vue";
import { renderToString } from "vue/server-renderer";
import { resolveRoute } from "./routes";

export { routes } from "./routes";

export const render = (path: string) => renderToString(createSSRApp(resolveRoute(path).component));
