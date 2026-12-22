<script setup lang="ts">
import type { IconPaths } from "./types";

/** Decorative stroke icon in the current text color. */
withDefaults(defineProps<{ icon: IconPaths; size?: number }>(), { size: 16 });
</script>

<template>
  <svg
    class="h-icon"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
    focusable="false"
  >
    <path v-for="path in icon" :key="path" :d="path" />
  </svg>
</template>

<style scoped>
.h-icon {
  flex-shrink: 0;
}
</style>
