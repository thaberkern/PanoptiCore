<template>
  <div class="h-card">
    <slot />
  </div>
</template>

<style scoped>
.h-card {
  display: flex;
  flex-direction: column;
  gap: 0.85rem;
  min-width: 0;
  padding: 1rem 1.25rem;
  border: 1px solid var(--border);
  border-radius: var(--pc-radius-lg);
  background: var(--surface);
}
</style>
