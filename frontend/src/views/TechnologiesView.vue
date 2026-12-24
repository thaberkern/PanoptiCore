<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import PageHeader from "@/components/PageHeader.vue";
import TechListTab from "@/components/technology/TechListTab.vue";
import TechOverviewTab from "@/components/technology/TechOverviewTab.vue";
import TechRisksTab from "@/components/technology/TechRisksTab.vue";
import TechUnassignedTab from "@/components/technology/TechUnassignedTab.vue";
import { HTab, HTabs } from "@/components/ui";

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

const tab = computed({
  get: () => (["technologies", "risks", "unassigned"].includes(String(route.query.tab)) ? String(route.query.tab) : "overview"),
  set: (value: string) => void router.replace({ query: value === "overview" ? {} : { tab: value } }),
});
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="t('tech.title')" />
    <HTabs v-model="tab" :label="t('tech.title')">
      <HTab value="overview" :label="t('tech.tabOverview')"><TechOverviewTab /></HTab>
      <HTab value="technologies" :label="t('tech.tabTechnologies')"><TechListTab /></HTab>
      <HTab value="risks" :label="t('tech.tabRisks')"><TechRisksTab /></HTab>
      <HTab value="unassigned" :label="t('tech.tabUnassigned')"><TechUnassignedTab /></HTab>
    </HTabs>
  </div>
</template>
