import type { Component } from "vue";
import App from "./App.vue";
import AboutPage from "./pages/AboutPage.vue";
import ContactPage from "./pages/ContactPage.vue";
import DevelopersPage from "./pages/DevelopersPage.vue";
import PrivacyPage from "./pages/PrivacyPage.vue";
import SelfHostingPage from "./pages/SelfHostingPage.vue";

export type Route = { component: Component; title?: string; description?: string };

// Home keeps the head from index.html; the prerender swaps in title/description for the rest.
export const routes: Record<string, Route> = {
  "/": { component: App },
  "/about": {
    component: AboutPage,
    title: "About BureauCat — Open-Source Task Manager",
    description: "BureauCat is an open-source, self-hosted task manager with approval workflows, built by Ameya Shenoy and released under AGPL-3.0.",
  },
  "/developers": {
    component: DevelopersPage,
    title: "BureauCat Developers — API, OpenAPI Spec and CLI",
    description: "Build on BureauCat: REST API reference, OpenAPI spec, personal access tokens, the bureaucat CLI and self-hosting quickstart.",
  },
  "/self-hosting": {
    component: SelfHostingPage,
    title: "Self-Host BureauCat — Docker, Binary and Configuration",
    description: "Run BureauCat on your own servers with Docker Compose or a single binary: PostgreSQL, S3-compatible storage, environment variables, upgrades and backups.",
  },
  "/contact": {
    component: ContactPage,
    title: "Contact BureauCat",
    description: "How to reach the BureauCat project: email, GitHub issues for bugs and feature requests, and private security reports.",
  },
  "/privacy": {
    component: PrivacyPage,
    title: "Privacy Policy — BureauCat",
    description: "Privacy policy for the BureauCat website and demo instance. No tracking cookies, no advertising.",
  },
};

export function resolveRoute(path: string): Route {
  const clean = path.replace(/\.html$/, "").replace(/(.)\/+$/, "$1");
  return routes[clean] ?? routes["/"]!;
}
