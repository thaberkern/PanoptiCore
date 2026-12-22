<script setup lang="ts">
import { watchEffect } from "vue";

/**
 * Harbor page header (SPEC-0021): optional breadcrumb, title with count,
 * subtitle, meta badges and right-aligned primary actions.
 */
const props = defineProps<{
  title: string;
  subtitle?: string;
  count?: number | string | null;
}>();

watchEffect(() => {
  document.title = `${props.title} · PanoptiCore`;
});
</script>

<template>
  <header class="pc-page-head">
    <div class="pc-page-head__text">
      <nav v-if="$slots.crumbs" class="pc-page-head__crumbs" aria-label="Breadcrumb">
        <slot name="crumbs" />
      </nav>
      <h1 class="pc-page-head__title">
        <span>{{ title }}</span>
        <span v-if="count !== undefined && count !== null" class="pc-page-head__count">{{ count }}</span>
        <slot name="title-extra" />
      </h1>
      <p v-if="subtitle" class="pc-page-head__subtitle">{{ subtitle }}</p>
      <div v-if="$slots.meta" class="pc-page-head__meta">
        <slot name="meta" />
      </div>
    </div>
    <div v-if="$slots.actions" class="pc-page-head__actions">
      <slot name="actions" />
    </div>
  </header>
</template>
