<script setup lang="ts">
import { OnyxHeadline, OnyxPageLayout } from "sit-onyx";
import { useI18n } from "vue-i18n";
import KpiScorecard from "@/components/KpiScorecard.vue";

const { t } = useI18n();
</script>

<template>
  <OnyxPageLayout>
    <div class="dashboard">
      <div class="dashboard__header">
        <OnyxHeadline is="h1">{{ t("dashboard.title") }}</OnyxHeadline>
        <p class="dashboard__subtitle">{{ t("dashboard.subtitle") }}</p>
      </div>

      <KpiScorecard />
    </div>
  </OnyxPageLayout>
</template>

<style scoped lang="scss">
.dashboard {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-xl);

  &__subtitle {
    margin-top: var(--onyx-spacing-2xs);
    color: var(--onyx-color-text-icons-neutral-medium);
  }
}
</style>
