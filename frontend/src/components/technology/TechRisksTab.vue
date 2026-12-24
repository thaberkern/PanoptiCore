<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { technologyApi, type TechAssetDTO, type TechRiskDTO } from "@/api/technology";
import LevelTag from "@/components/technology/LevelTag.vue";
import RiskCause from "@/components/technology/RiskCause.vue";
import TaskFormDialog from "@/components/tasks/TaskFormDialog.vue";
import { HButton, HTable } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { useAuthStore } from "@/stores/auth";
import { supportText, TECH_LEVELS } from "@/utils/technology";

const { t } = useI18n();
const authStore = useAuthStore();
const { busy, error, status, run } = useAction();
/** Application for which a task is being created. */
const taskFor = ref<TechAssetDTO | null>(null);
const level = ref("");
const until = ref("");
const items = ref<(TechAssetDTO & { risk: TechRiskDTO })[]>([]);
const total = ref(0);

function load(more = false) {
  return run(async (token) => {
    const page = await technologyApi.risks(token, {
      type: "Application",
      level: level.value,
      until: until.value,
      limit: 50,
      offset: more ? items.value.length : 0,
    });
    items.value = more ? [...items.value, ...page.items] : page.items;
    total.value = page.total;
  });
}
watch([level, until], () => load());
onMounted(() => load());
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <select v-model="level" :aria-label="t('tech.risk')">
        <option value="">{{ t("tech.allLevels") }}</option>
        <option v-for="l in TECH_LEVELS" :key="l" :value="l">{{ t(`tech.level.${l}`) }}</option>
      </select>
      <label class="pc-toolbar__label">{{ t("tech.until") }} <input v-model="until" type="date" class="pc-input" /></label>
    </div>
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <HTable :is-empty="items.length === 0 && !busy">
      <template #head>
        <tr>
          <th>{{ t("tech.application") }}</th>
          <th>{{ t("tech.risk") }}</th>
          <th>{{ t("tech.supportEnd") }}</th>
          <th>{{ t("tech.cause") }}</th>
          <th v-if="authStore.canEdit"><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>
      <tr v-for="item in items" :key="item.id">
        <td><RouterLink :to="`/inventory/${item.id}?tab=bom`" class="pc-name-link">{{ item.name }}</RouterLink></td>
        <td><LevelTag :level="item.risk.level" :accepted="item.risk.accepted" /></td>
        <td>{{ supportText(item.risk.support_end) }}</td>
        <td>
          <RiskCause v-if="item.risk.cause" :cause="item.risk.cause" />
          <span v-if="item.risk.unknown_count > 0" class="pc-muted">
            {{ t("tech.unknownEntries", { count: item.risk.unknown_count }, item.risk.unknown_count) }}
          </span>
        </td>
        <td v-if="authStore.canEdit">
          <HButton :label="t('tasks.new')" variant="ghost" size="sm" @click="taskFor = item" />
        </td>
      </tr>
      <template #empty>
        <p class="pc-empty pc-empty__text">{{ t("tech.noRisks") }}</p>
      </template>
    </HTable>
    <div v-if="items.length < total">
      <HButton
        :label="t('inventory.loadMoreChildren', { loaded: items.length, total })"
        variant="secondary"
        size="sm"
        :loading="busy"
        @click="load(true)"
      />
    </div>
    <TaskFormDialog
      v-if="taskFor"
      :task="null"
      :component="taskFor"
      :title="`${t('tech.risk')}: ${taskFor.name}`"
      @close="taskFor = null"
      @saved="((status = $event), (taskFor = null))"
    />
  </div>
</template>
