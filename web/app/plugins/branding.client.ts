export default defineNuxtPlugin(async () => {
  const { fetchBranding, faviconUrl } = useSettings();
  const { festiveActive } = useFestive();
  await fetchBranding();

  useHead({
    link: computed(() => {
      if (faviconUrl.value) {
        return [
          { key: "favicon", rel: "icon", href: faviconUrl.value },
          { key: "favicon-ico", rel: "icon", href: faviconUrl.value },
        ];
      }
      if (festiveActive.value) {
        return [
          { key: "favicon", rel: "icon", type: "image/svg+xml", href: "/logo-festive.svg?v=5" },
          { key: "favicon-ico", rel: "icon", type: "image/svg+xml", href: "/logo-festive.svg?v=5" },
        ];
      }
      return [];
    }),
  });
});
