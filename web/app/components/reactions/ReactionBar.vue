<script setup lang="ts">
import { toast } from "vue-sonner";
import type { ReactionSummary, ReactionUser } from "~/types";
import { Avatar, AvatarFallback, AvatarImage } from "~/components/ui/avatar";
import { HoverCard, HoverCardContent, HoverCardTrigger } from "~/components/ui/hover-card";
import { cn } from "~/lib/utils";

const props = withDefaults(
  defineProps<{
    projectKey: string;
    taskNum: number;
    commentId?: string;
    pickerWhenEmpty?: boolean;
  }>(),
  { pickerWhenEmpty: true }
);

const { user } = useAuth();
const { load, reactionsFor, toggle } = useReactions(
  () => props.projectKey,
  () => props.taskNum
);

const reactions = computed(() => reactionsFor(props.commentId));
const mine = computed(() => reactions.value.filter((r) => r.reacted).map((r) => r.emoji));
const busy = ref(false);

async function onToggle(emoji: string) {
  if (busy.value) return;
  busy.value = true;
  const result = await toggle(emoji, props.commentId);
  busy.value = false;
  if (!result.success) toast.error(result.error || "Failed to update reaction");
}

function displayName(u: ReactionUser): string {
  return `${u.first_name} ${u.last_name}`.trim() || u.username;
}

function describe(r: ReactionSummary): string {
  return `${r.users.map(displayName).join(", ")} reacted with ${r.emoji}`;
}

onMounted(() => load(!props.commentId));
watch(() => `${props.projectKey}#${props.taskNum}`, () => load(!props.commentId));
</script>

<template>
  <div v-if="reactions.length || pickerWhenEmpty" class="flex flex-wrap items-center gap-1">
    <HoverCard v-for="r in reactions" :key="r.emoji" :open-delay="250" :close-delay="100">
      <HoverCardTrigger as-child>
        <button
          type="button"
          :aria-label="describe(r)"
          :aria-pressed="r.reacted"
          :disabled="busy"
          :class="cn(
            'inline-flex h-6 items-center gap-1 rounded-full border px-2 text-xs tabular-nums transition-colors hover:bg-accent disabled:opacity-60',
            r.reacted ? 'border-primary/40 bg-primary/10 text-foreground' : 'text-muted-foreground',
          )"
          @click="onToggle(r.emoji)"
        >
          <span class="text-sm leading-none">{{ r.emoji }}</span>
          <span>{{ r.count }}</span>
        </button>
      </HoverCardTrigger>
      <HoverCardContent align="start" class="w-60 p-0">
        <div class="flex items-center gap-2 border-b px-3 py-2">
          <span class="text-xl leading-none">{{ r.emoji }}</span>
          <span class="text-xs text-muted-foreground">
            {{ r.count }} {{ r.count === 1 ? "reaction" : "reactions" }}
          </span>
        </div>
        <ul class="max-h-56 space-y-0.5 overflow-y-auto p-1.5">
          <li v-for="u in r.users" :key="u.id">
            <NuxtLink
              :to="`/profile/${u.id}`"
              class="flex items-center gap-2 rounded-md px-1.5 py-1 text-sm hover:bg-accent"
            >
              <Avatar class="size-6">
                <AvatarImage v-if="u.avatar_url" :src="u.avatar_url" />
                <AvatarFallback class="text-[10px]" :seed="u.id">
                  {{ u.first_name?.[0] }}{{ u.last_name?.[0] }}
                </AvatarFallback>
              </Avatar>
              <span class="truncate">{{ displayName(u) }}</span>
              <span v-if="u.id === user?.id" class="ml-auto shrink-0 text-xs text-muted-foreground">You</span>
            </NuxtLink>
          </li>
        </ul>
      </HoverCardContent>
    </HoverCard>
    <ReactionPicker :selected="mine" :disabled="busy" @select="onToggle" />
  </div>
</template>
