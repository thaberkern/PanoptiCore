<script setup lang="ts">
import type { StatusColor } from "./types";

withDefaults(defineProps<{ label: string; color?: StatusColor }>(), { color: "neutral" });
</script>

<template>
  <span class="h-tag" :class="`h-tag--${color}`">{{ label }}</span>
</template>

<style scoped lang="scss">
.h-tag {
  display: inline-flex;
  align-items: center;
  padding: 0.1rem 0.5rem;
  border: 1px solid transparent;
  border-radius: 6px;
  font-size: 0.72rem;
  font-weight: 600;
  letter-spacing: 0.02em;
  line-height: 1.1rem;
  white-space: nowrap;

  &--neutral {
    background: var(--surface-2);
    border-color: var(--border);
    color: var(--muted);
  }

  &--success {
    background: var(--ok-soft);
    color: var(--accent-text);
  }

  &--info {
    background: var(--info-soft);
    color: var(--info-text);
  }

  &--warning {
    background: var(--warn-soft);
    color: var(--warn-text);
  }

  &--danger {
    background: var(--neg-soft);
    color: var(--neg-text);
  }
}
</style>
