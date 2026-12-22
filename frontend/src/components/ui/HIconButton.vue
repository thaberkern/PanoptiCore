<script setup lang="ts">
import HIcon from "./HIcon.vue";
import type { IconPaths } from "./types";

/** Icon-only button, `label` is its accessible name and tooltip. */
withDefaults(
  defineProps<{
    icon: IconPaths;
    label: string;
    tone?: "neutral" | "danger";
    disabled?: boolean;
  }>(),
  { tone: "neutral" },
);
</script>

<template>
  <button
    type="button"
    class="h-icon-btn"
    :class="`h-icon-btn--${tone}`"
    :aria-label="label"
    :title="label"
    :disabled="disabled"
  >
    <HIcon :icon="icon" />
  </button>
</template>

<style scoped lang="scss">
.h-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 30px;
  height: 30px;
  padding: 0;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: var(--muted);
  cursor: pointer;
  transition: background-color 0.15s, color 0.15s;

  &:hover:not(:disabled) {
    background: var(--hover);
    color: var(--foreground);
  }

  &--danger:hover:not(:disabled) {
    background: var(--neg-soft);
    color: var(--neg-text);
  }

  &:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }

  &:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }
}

@media (prefers-reduced-motion: reduce) {
  .h-icon-btn {
    transition: none;
  }
}
</style>
