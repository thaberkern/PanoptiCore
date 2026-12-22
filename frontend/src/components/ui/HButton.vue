<script setup lang="ts">
import type { ButtonVariant } from "./types";

/** Harbor button. Never submits a form unless `type="submit"` is set. */
withDefaults(
  defineProps<{
    label?: string;
    variant?: ButtonVariant;
    size?: "md" | "sm";
    type?: "button" | "submit" | "reset";
    loading?: boolean;
    disabled?: boolean;
  }>(),
  { label: undefined, variant: "primary", size: "md", type: "button" },
);
</script>

<template>
  <button
    class="h-btn"
    :class="[`h-btn--${variant}`, `h-btn--${size}`, { 'is-loading': loading }]"
    :type="type"
    :disabled="disabled || loading"
    :aria-busy="loading || undefined"
  >
    <span class="h-btn__label"><slot>{{ label }}</slot></span>
    <span v-if="loading" class="h-btn__spinner" aria-hidden="true" />
  </button>
</template>

<style scoped lang="scss">
.h-btn {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: var(--pc-control-h);
  max-width: 100%;
  padding: 0.45rem 0.95rem;
  border: 1px solid transparent;
  border-radius: var(--pc-radius);
  font: inherit;
  font-size: 0.875rem;
  font-weight: 500;
  line-height: 1.2;
  cursor: pointer;
  transition: background-color 0.15s, border-color 0.15s, box-shadow 0.15s, color 0.15s;

  &:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }

  &:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  &--sm {
    min-height: var(--pc-control-h-sm);
    padding: 0.3rem 0.7rem;
    font-size: 0.8rem;
  }

  &--primary {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-fg);

    &:not(:focus-visible) {
      box-shadow: var(--accent-shadow);
    }

    &:hover:not(:disabled) {
      background: var(--accent-strong);
      border-color: var(--accent-strong);
    }
  }

  &--secondary {
    background: var(--surface);
    border-color: var(--border-strong);
    color: var(--foreground);

    &:hover:not(:disabled) {
      background: linear-gradient(var(--hover), var(--hover)), var(--surface);
    }
  }

  &--ghost {
    background: transparent;
    color: var(--muted);

    &:hover:not(:disabled) {
      background: var(--hover);
      color: var(--foreground);
    }
  }

  &--danger {
    background: var(--neg);
    border-color: var(--neg);
    color: var(--neg-fg);

    &:hover:not(:disabled) {
      background: color-mix(in srgb, var(--neg) 88%, black);
    }
  }

  &__label {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
  }

  /* Keeps the button width while the spinner covers the label. */
  &.is-loading &__label {
    opacity: 0;
  }

  &__spinner {
    position: absolute;
    width: 1rem;
    height: 1rem;
    border: 2px solid currentColor;
    border-right-color: transparent;
    border-radius: 50%;
    animation: h-btn-spin 0.8s linear infinite;
  }
}

@keyframes h-btn-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .h-btn {
    transition: none;
  }

  .h-btn__spinner {
    animation-duration: 3s;
  }
}
</style>
