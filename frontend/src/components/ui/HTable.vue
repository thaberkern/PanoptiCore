<script setup lang="ts">
/**
 * Harbor table frame around native rows. Column widths, sorting and row
 * behaviour stay in the view. With `isEmpty` the `empty` slot is shown.
 */
defineProps<{ striped?: boolean; isEmpty?: boolean }>();
</script>

<template>
  <div class="h-table" :class="{ 'h-table--striped': striped }">
    <div class="h-table__scroll">
      <table>
        <thead v-if="$slots.head">
          <slot name="head" />
        </thead>
        <tbody>
          <slot />
        </tbody>
      </table>
    </div>
    <div v-if="isEmpty && $slots.empty" class="h-table__empty">
      <slot name="empty" />
    </div>
    <div v-if="$slots.footer" class="h-table__footer">
      <slot name="footer" />
    </div>
  </div>
</template>

<style scoped lang="scss">
/* Low specificity on purpose: views may adjust single cells with one class. */
.h-table {
  min-width: 0;
  max-width: 100%;
  border: 1px solid var(--border);
  border-radius: var(--pc-radius-lg);
  background: var(--surface);
  overflow: hidden;

  /* Positioned so that `.pc-sr-only` cell texts scroll with the table. */
  &__scroll {
    position: relative;
    overflow-x: auto;
  }

  table {
    width: 100%;
    /* Collapsed borders vanish behind sticky cells. */
    border-collapse: separate;
    border-spacing: 0;
  }

  &__empty,
  &__footer {
    border-top: 1px solid var(--border);
  }

  &__footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    flex-wrap: wrap;
    padding: 0.5rem 0.75rem;
  }
}

:where(.h-table) :deep(th) {
  padding: 0.55rem 0.75rem;
  background: var(--surface-2);
  border-bottom: 1px solid var(--border);
  color: var(--muted);
  font-size: 0.72rem;
  font-weight: 500;
  letter-spacing: 0.05em;
  text-align: left;
  text-transform: uppercase;
}

:where(.h-table) :deep(td) {
  padding: 0.6rem 0.75rem;
  color: var(--foreground);
  font-size: 0.875rem;
  font-variant-numeric: tabular-nums;
  vertical-align: middle;
}

:where(.h-table) :deep(tbody tr + tr td) {
  border-top: 1px solid var(--border-subtle);
}

:where(.h-table) :deep(tbody tr:hover) {
  background: var(--hover);
}

:where(.h-table) :deep(td strong) {
  font-weight: 500;
}

:where(.h-table--striped) :deep(tbody tr:nth-child(even):not(:hover)) {
  background: var(--surface-2);
}
</style>
