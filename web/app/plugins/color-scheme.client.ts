export default defineNuxtPlugin(() => {
  const { scheme } = useColorScheme();
  watch(
    scheme,
    (value) => {
      if (value === "default") delete document.documentElement.dataset.colorScheme;
      else document.documentElement.dataset.colorScheme = value;
    },
    { immediate: true }
  );
});
