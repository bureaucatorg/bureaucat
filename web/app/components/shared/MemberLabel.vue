<script setup lang="ts">
import type { ProjectMember } from "~/types";

defineProps<{ member: ProjectMember }>();
</script>

<template>
  <Avatar class="size-5">
    <AvatarImage v-if="member.avatar_url" :src="member.avatar_url" />
    <AvatarFallback class="text-[10px]" :seed="member.user_id">
      {{ member.first_name[0] }}{{ member.last_name[0] }}
    </AvatarFallback>
  </Avatar>
  <span class="truncate">{{ member.first_name }} {{ member.last_name }}</span>
  <span v-if="member.deactivated" class="shrink-0 text-xs text-muted-foreground">(deactivated)</span>
</template>
