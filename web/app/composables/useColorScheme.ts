import { createSharedComposable, useLocalStorage } from "@vueuse/core";

export const useColorScheme = createSharedComposable(() => {
  const saved = useLocalStorage<string>("bureaucat-color-scheme", "default");

  const scheme = computed<ColorScheme>({
    get: () => COLOR_SCHEMES.find((s) => s.value === saved.value)?.value ?? "default",
    set: (value) => {
      saved.value = value;
    },
  });

  return { scheme };
});
