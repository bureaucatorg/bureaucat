import { useLocalStorage } from "@vueuse/core";

const MAX_RECENT = 24;

export function useRecentEmojis() {
  const recent = useLocalStorage<string[]>("bureaucat:recent-emojis", []);

  function remember(emoji: string) {
    recent.value = [emoji, ...recent.value.filter((e) => e !== emoji)].slice(0, MAX_RECENT);
  }

  return { recent, remember };
}
