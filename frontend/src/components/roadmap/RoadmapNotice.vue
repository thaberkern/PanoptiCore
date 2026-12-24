<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { roadmapApi, type RoadmapSummaryDTO } from "@/api/roadmap";
import { useAuthStore } from "@/stores/auth";

/** Deviations, conflicts and overdue changes on the dashboard, only if there are any. */
const { t } = useI18n();
const authStore = useAuthStore();
const summary = ref<RoadmapSummaryDTO | null>(null);
onMounted(async () => {
  try {
    if (authStore.accessToken) summary.value = await roadmapApi.summary(authStore.accessToken);
  } catch {
    // The dashboard works without these numbers.
  }
});
</script>

<template>
  <div v-if="summary && summary.deviations + summary.conflicts + summary.overdue_changes > 0" class="pc-chips">
    <span class="pc-toolbar__label">{{ t("roadmap.title") }}</span>
    <RouterLink v-if="summary.deviations > 0" class="pc-chip" :to="{ path: '/roadmap', query: { only: 'deviations' } }">
      {{ t("roadmap.summary.deviations", { count: summary.deviations }, summary.deviations) }}
    </RouterLink>
    <RouterLink v-if="summary.conflicts > 0" class="pc-chip" :to="{ path: '/roadmap', query: { only: 'conflicts' } }">
      {{ t("roadmap.summary.conflicts", { count: summary.conflicts }, summary.conflicts) }}
    </RouterLink>
    <RouterLink v-if="summary.overdue_changes > 0" class="pc-chip" :to="{ path: '/roadmap', query: { only: 'changes' } }">
      {{ t("roadmap.summary.overdue", { count: summary.overdue_changes }, summary.overdue_changes) }}
    </RouterLink>
  </div>
</template>

<style scoped lang="scss">
.pc-chip {
  text-decoration: none;
}
</style>
