<script setup lang="ts">
import { computed, useId } from "vue";

/**
 * Label, hint and error around one form control. The control receives
 * `id`, `describedby` and `invalid` through the default slot.
 */
const props = defineProps<{
  label: string;
  required?: boolean;
  hint?: string;
  error?: string;
}>();

const id = useId();
const message = computed(() => props.error || props.hint);
const messageId = computed(() => (message.value ? `${id}-message` : undefined));
</script>

<template>
  <div class="h-field">
    <label class="h-field__label" :for="id">
      {{ label }} <span v-if="required" class="h-field__required" aria-hidden="true">*</span>
    </label>
    <slot :id="id" :describedby="messageId" :invalid="Boolean(error)" />
    <span v-if="message" :id="messageId" class="h-field__message" :class="{ 'is-error': error }">{{ message }}</span>
  </div>
</template>

<style scoped lang="scss">
.h-field {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  min-width: 0;

  &__label {
    color: var(--foreground);
    font-size: 0.8rem;
    font-weight: 500;
  }

  &__required {
    color: var(--neg-text);
  }

  &__message {
    color: var(--muted);
    font-size: 0.75rem;
    line-height: 1.4;

    &.is-error {
      color: var(--neg-text);
    }
  }
}
</style>
