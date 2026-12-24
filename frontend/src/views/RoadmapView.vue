<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import PageHeader from "@/components/PageHeader.vue";
import InitiativesTab from "@/components/roadmap/InitiativesTab.vue";
import ScenariosTab from "@/components/roadmap/ScenariosTab.vue";
import TimelineTab from "@/components/roadmap/TimelineTab.vue";
import { HTab, HTabs } from "@/components/ui";

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const tab = computed({
  get: () => (["initiatives", "scenarios"].includes(String(route.query.tab)) ? String(route.query.tab) : "timeline"),
  set: (value: string) => void router.replace({ query: value === "timeline" ? {} : { tab: value } }),
});
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="t('roadmap.title')" />
    <HTabs v-model="tab" :label="t('roadmap.title')">
      <HTab value="timeline" :label="t('roadmap.timeline')"><TimelineTab /></HTab>
      <HTab value="initiatives" :label="t('roadmap.initiatives')"><InitiativesTab /></HTab>
      <HTab value="scenarios" :label="t('roadmap.scenarios')"><ScenariosTab /></HTab>
    </HTabs>
  </div>
</template>
