<script setup lang="ts">
const { festiveActive } = useFestive();

withDefaults(defineProps<{
  size?: number;
}>(), {
  size: 32,
});
</script>

<template>
  <svg
    :width="size"
    :height="size"
    :viewBox="festiveActive ? '-2 -4 36 36' : '0 0 32 32'"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
  >
    <!-- Cat ears -->
    <path d="M5.5 14L2.5 3L13 10Z" class="fill-amber-500" />
    <path d="M26.5 14L29.5 3L19 10Z" class="fill-amber-500" />
    <!-- Inner ears -->
    <path d="M7 12L4.5 5.5L11.5 9.5Z" class="fill-amber-600" />
    <path d="M25 12L27.5 5.5L20.5 9.5Z" class="fill-amber-600" />
    <!-- Head -->
    <circle cx="16" cy="18" r="11" class="fill-amber-500" />
    <!-- Glasses - round nerdy frames -->
    <circle cx="11.5" cy="16.5" r="3.8" class="stroke-zinc-950" stroke-width="1" fill="none" />
    <circle cx="20.5" cy="16.5" r="3.8" class="stroke-zinc-950" stroke-width="1" fill="none" />
    <!-- Glasses bridge -->
    <path d="M15.3 16C15.5 15.2 16.5 15.2 16.7 16" class="stroke-zinc-950" stroke-width="0.8" fill="none" />
    <!-- Eyes - big round nerdy eyes -->
    <ellipse cx="11.5" cy="16.8" rx="1.8" ry="2" class="fill-zinc-950" />
    <ellipse cx="20.5" cy="16.8" rx="1.8" ry="2" class="fill-zinc-950" />
    <!-- Pupils - looking slightly up (curious) -->
    <circle cx="11.8" cy="16.2" r="0.9" class="fill-amber-500" />
    <circle cx="20.8" cy="16.2" r="0.9" class="fill-amber-500" />
    <!-- Eye glint -->
    <circle cx="12.3" cy="15.7" r="0.45" class="fill-zinc-50" />
    <circle cx="21.3" cy="15.7" r="0.45" class="fill-zinc-50" />
    <!-- Nose -->
    <path d="M14.8 21L16 20L17.2 21Z" class="fill-amber-700" />
    <!-- Small content smile -->
    <path
      d="M14 22.5C14.8 23.2 17.2 23.2 18 22.5"
      class="stroke-amber-800"
      stroke-width="0.7"
      stroke-linecap="round"
      fill="none"
    />
    <!-- Whiskers -->
    <line x1="2" y1="17.5" x2="7.5" y2="19" class="stroke-amber-600" stroke-width="0.5" stroke-linecap="round" />
    <line x1="1.5" y1="20.5" x2="7.5" y2="20.5" class="stroke-amber-600" stroke-width="0.5" stroke-linecap="round" />
    <line x1="30" y1="17.5" x2="24.5" y2="19" class="stroke-amber-600" stroke-width="0.5" stroke-linecap="round" />
    <line x1="30.5" y1="20.5" x2="24.5" y2="20.5" class="stroke-amber-600" stroke-width="0.5" stroke-linecap="round" />
    <g v-if="festiveActive" transform="translate(16 11.2) scale(1.4) translate(-16 -10.3)">
      <path d="M12.75 7.9C13 3.7 15 2.08 17.73 1.69L18.64 2.66C18.35 4.34 19.2 6.29 19.45 7.9Z" fill="#DC2626" />
      <rect x="11.2" y="7.8" width="9.6" height="2.5" rx="1.25" fill="#FFFFFF" stroke="#E2E8F0" stroke-width="0.4" />
      <circle cx="19" cy="1.5" r="1.25" fill="#FFFFFF" stroke="#E2E8F0" stroke-width="0.4" />
    </g>
  </svg>
</template>
