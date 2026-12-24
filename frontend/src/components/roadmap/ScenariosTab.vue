<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";
import { roadmapApi, type ScenarioDTO } from "@/api/roadmap";
import { iconCopy } from "@/assets/icons";
import ScenarioDialog from "@/components/roadmap/ScenarioDialog.vue";
import { HButton, HIconButton, HTable, HTag } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { useAuthStore } from "@/stores/auth";
import { formatDate } from "@/utils/format";
import { scenarioColor } from "@/utils/roadmap";

const { t, locale } = useI18n();
const router = useRouter();
const authStore = useAuthStore();
const { error, run } = useAction();
const scenarios = ref<ScenarioDTO[] | null>(null);
const selected = ref<string[]>(["today", "initiatives"]);
const creating = ref<{ copyOf?: ScenarioDTO } | null>(null);
onMounted(() => run(async (token) => (scenarios.value = (await roadmapApi.scenarios(token)).items)));

const compare = () => router.push({ path: "/roadmap/compare", query: { ids: selected.value.join(",") } });
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <template v-if="scenarios && scenarios.length > 0">
        <label class="pc-check"><input v-model="selected" type="checkbox" value="today" /> {{ t("roadmap.compare.today") }}</label>
        <label class="pc-check"><input v-model="selected" type="checkbox" value="initiatives" /> {{ t("roadmap.compare.initiatives") }}</label>
        <HButton :label="t('roadmap.scenario.compare')" variant="secondary" :disabled="selected.length < 2 || selected.length > 4" @click="compare" />
        <span class="pc-hint">{{ t("roadmap.scenario.compareHint") }}</span>
      </template>
      <span class="pc-toolbar__spacer" />
      <HButton v-if="authStore.canEdit" :label="t('roadmap.scenario.new')" @click="creating = {}" />
    </div>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <HTable v-if="scenarios && scenarios.length > 0">
      <template #head>
        <tr>
          <th><span class="pc-sr-only">{{ t("roadmap.scenario.compare") }}</span></th>
          <th>{{ t("roadmap.scenario.name") }}</th>
          <th>{{ t("roadmap.status") }}</th>
          <th>{{ t("roadmap.scenario.targetDate") }}</th>
          <th>{{ t("roadmap.owner") }}</th>
          <th>{{ t("roadmap.scenario.changes") }}</th>
          <th>{{ t("roadmap.scenario.updated") }}</th>
          <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>
      <tr v-for="s in scenarios" :key="s.id">
        <td><input v-model="selected" type="checkbox" :value="s.id" :aria-label="t('roadmap.scenario.selectFor', { name: s.name })" /></td>
        <td><RouterLink :to="`/scenarios/${s.id}`" class="pc-name-link">{{ s.name }}</RouterLink></td>
        <td><HTag :label="t(`roadmap.scenario.status.${s.status}`)" :color="scenarioColor(s.status)" /></td>
        <td>{{ formatDate(s.target_date, locale) }}</td>
        <td>{{ s.owner?.name ?? "—" }}</td>
        <td>{{ s.changes_count }}</td>
        <td class="pc-muted">{{ formatDate(s.updated_at, locale) }}</td>
        <td>
          <div class="pc-row-actions">
            <HIconButton v-if="authStore.canEdit" :icon="iconCopy" :label="t('roadmap.scenario.copy')" @click="creating = { copyOf: s }" />
          </div>
        </td>
      </tr>
    </HTable>
    <div v-else-if="scenarios" class="pc-empty">
      <p class="pc-empty__title">{{ t("roadmap.scenario.empty") }}</p>
      <p class="pc-empty__text">{{ t("roadmap.scenario.emptyText") }}</p>
    </div>
    <ScenarioDialog v-if="creating" :copy-of="creating.copyOf" @close="creating = null" @saved="(s) => router.push(`/scenarios/${s.id}`)" />
  </div>
</template>
