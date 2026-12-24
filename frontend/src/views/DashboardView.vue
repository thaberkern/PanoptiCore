<script setup lang="ts">
import { useI18n } from "vue-i18n";
import KpiScorecard from "@/components/KpiScorecard.vue";
import PageHeader from "@/components/PageHeader.vue";
import RoadmapNotice from "@/components/roadmap/RoadmapNotice.vue";

const { t } = useI18n();
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="t('dashboard.title')" />
    <RoadmapNotice />
    <KpiScorecard />
  </div>
</template>
