<script setup lang="ts">
/** One tab inside `HTabs`; the default slot is the panel content. */
defineProps<{ value: string; label: string }>();
</script>

<template>
  <slot />
</template>
