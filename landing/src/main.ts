import { createApp, createSSRApp } from "vue";
import { resolveRoute } from "./routes";
import "./style.css";

const route = resolveRoute(location.pathname);
if (route.title) document.title = route.title;

const prerendered = document.getElementById("app")?.hasChildNodes();
(prerendered ? createSSRApp : createApp)(route.component).mount("#app");
