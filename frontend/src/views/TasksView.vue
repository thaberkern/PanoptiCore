<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import PageHeader from "@/components/PageHeader.vue";
import MyTasksTab from "@/components/tasks/MyTasksTab.vue";
import SurveysTab from "@/components/tasks/SurveysTab.vue";
import { HTab, HTabs } from "@/components/ui";
import { useAuthStore } from "@/stores/auth";

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const authStore = useAuthStore();
const tab = computed({
  get: () => (route.query.tab === "surveys" && authStore.canEdit ? "surveys" : "mine"),
  set: (value: string) => void router.replace({ query: value === "mine" ? {} : { tab: value } }),
});
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="t('tasks.title')" />
    <HTabs v-if="authStore.canEdit" v-model="tab" :label="t('tasks.title')">
      <HTab value="mine" :label="t('tasks.mine')"><MyTasksTab /></HTab>
      <HTab value="surveys" :label="t('surveys.title')"><SurveysTab /></HTab>
    </HTabs>
    <MyTasksTab v-else />
  </div>
</template>
