export interface EmojiEntry {
  emoji: string;
  name: string;
}

export type EmojiGroupId =
  | "smileys"
  | "animals"
  | "food"
  | "activity"
  | "travel"
  | "objects"
  | "symbols"
  | "flags";

export interface EmojiGroup {
  id: EmojiGroupId;
  name: string;
  emojis: EmojiEntry[];
}

export const QUICK_REACTIONS = ["👍", "👎", "😄", "🎉", "😕", "❤️", "🚀", "👀"];

// Newer emojis render as tofu on older OSes, so cap the version offered.
const MAX_EMOJI_VERSION = 15.0;

const LAYOUT: { id: EmojiGroupId; name: string; sources: string[] }[] = [
  { id: "smileys", name: "Smileys & People", sources: ["Smileys & Emotion", "People & Body"] },
  { id: "animals", name: "Animals & Nature", sources: ["Animals & Nature"] },
  { id: "food", name: "Food & Drink", sources: ["Food & Drink"] },
  { id: "activity", name: "Activity", sources: ["Activities"] },
  { id: "travel", name: "Travel & Places", sources: ["Travel & Places"] },
  { id: "objects", name: "Objects", sources: ["Objects"] },
  { id: "symbols", name: "Symbols", sources: ["Symbols"] },
  { id: "flags", name: "Flags", sources: ["Flags"] },
];

interface RawEmoji {
  emoji: string;
  name: string;
  emoji_version?: string;
}

type RawData = { name: string; emojis: RawEmoji[] }[] | Record<string, RawEmoji[]>;

let groups: Promise<EmojiGroup[]> | null = null;

export function loadEmojiGroups(): Promise<EmojiGroup[]> {
  groups ??= import("unicode-emoji-json/data-by-group.json")
    .then((mod) => {
      const raw = (mod.default ?? mod) as RawData;
      const list = Array.isArray(raw)
        ? raw
        : Object.entries(raw).map(([name, emojis]) => ({ name, emojis }));
      const bySource = new Map(list.map((g) => [g.name, g.emojis]));
      return LAYOUT.map(({ id, name, sources }) => ({
        id,
        name,
        emojis: sources
          .flatMap((s) => bySource.get(s) ?? [])
          .filter((e) => !e.emoji_version || parseFloat(e.emoji_version) <= MAX_EMOJI_VERSION)
          .map((e) => ({ emoji: e.emoji, name: e.name })),
      })).filter((g) => g.emojis.length > 0);
    })
    .catch((err) => {
      groups = null;
      throw err;
    });
  return groups;
}
