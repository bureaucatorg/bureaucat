<script setup lang="ts">
import type { ProjectMember } from "~/types";

const props = defineProps<{
  members: ProjectMember[];
  placeholder?: string;
  disabled?: boolean;
}>();

const ids = defineModel<string[]>({ required: true });

const selected = computed(() =>
  ids.value.flatMap((id) => props.members.find((m) => m.user_id === id) ?? [])
);
const available = computed(() =>
  props.members.filter((m) => !m.deactivated && !ids.value.includes(m.user_id))
);
</script>

<template>
  <TokenSelect
    :selected="selected"
    :available="available"
    :get-key="(m) => m.user_id"
    :get-search-text="(m) => `${m.first_name} ${m.last_name} ${m.username}`"
    :disabled="disabled"
    :placeholder="placeholder"
    empty-text="No users found"
    @add="(m) => (ids = [...ids, m.user_id])"
    @remove="(m) => (ids = ids.filter((id) => id !== m.user_id))"
  >
    <template #chip="{ item }">
      <MemberLabel :member="item" />
    </template>
    <template #option="{ item }">
      <MemberLabel :member="item" />
    </template>
  </TokenSelect>
</template>
