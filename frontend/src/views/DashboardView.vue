<script setup lang="ts">
import { OnyxPageLayout } from "sit-onyx";
import { useI18n } from "vue-i18n";
import KpiScorecard from "@/components/KpiScorecard.vue";
import PageHeader from "@/components/PageHeader.vue";

const { t } = useI18n();
</script>

<template>
  <OnyxPageLayout>
    <div class="pc-page">
      <PageHeader :title="t('dashboard.title')" :subtitle="t('dashboard.subtitle')" />
      <KpiScorecard />
    </div>
  </OnyxPageLayout>
</template>
