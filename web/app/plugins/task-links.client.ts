// Task badges are v-html anchors, so route their clicks in the app like a NuxtLink.
export default defineNuxtPlugin(() => {
  document.addEventListener("click", (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const link = (e.target as Element).closest<HTMLAnchorElement>("a.task-link");
    if (!link || link.origin !== window.location.origin) return;
    e.preventDefault();
    navigateTo(link.pathname + link.search + link.hash);
  });
});
