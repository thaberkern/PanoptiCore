<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { type AssetDTO, type ComparisonColumnDTO, roadmapApi } from "@/api/roadmap";
import PageHeader from "@/components/PageHeader.vue";
import ConflictList from "@/components/roadmap/ConflictList.vue";
import { HTable, HTag } from "@/components/ui";
import type { StatusColor } from "@/components/ui/types";
import { useAction } from "@/composables/useAction";
import { formatDate } from "@/utils/format";
import { addDays, today } from "@/utils/roadmap";

const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const { busy, error, run } = useAction();
const columns = ref<ComparisonColumnDTO[]>([]);
const date = computed({
  get: () => String(route.query.date ?? ""),
  set: (value) => void router.replace({ query: { ...route.query, date: value || undefined } }),
});
watch(
  () => route.fullPath,
  () => {
    if (route.name !== "scenario-compare") return;
    void run(async (token) => (columns.value = (await roadmapApi.compare(token, String(route.query.ids ?? "").split(","), date.value)).columns));
  },
  { immediate: true },
);

const LISTS = [
  { key: "introduced", label: "introduced" },
  { key: "retired", label: "retired" },
  { key: "unsupported_capabilities", label: "unsupported" },
] as const;
const COLORS: Record<string, StatusColor> = { green: "success", yellow: "warning", red: "danger" };

function kpiValue(kpi: ComparisonColumnDTO["kpis"][number]): string {
  if (kpi.value === null) return "—";
  return `${kpi.value.toLocaleString(locale.value, { maximumFractionDigits: 1 })}${kpi.unit === "percent" ? " %" : ""}`;
}
/** Difference to the first column. */
function delta(value: number | null, first: number | null): string {
  if (value === null || first === null) return "";
  const diff = Math.round((value - first) * 10) / 10;
  return diff === 0 ? "" : `${diff > 0 ? "+" : "−"}${Math.abs(diff).toLocaleString(locale.value)}`;
}
const isLive = (a: AssetDTO) => !a.id.startsWith("draft:");
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="t('roadmap.compare.title')">
      <template #crumbs>
        <RouterLink :to="{ path: '/roadmap', query: { tab: 'scenarios' } }">{{ t("roadmap.scenarios") }}</RouterLink>
      </template>
    </PageHeader>
    <div class="pc-toolbar">
      <label class="compare__date">
        {{ t("roadmap.compare.date") }}
        <input v-model.lazy="date" type="date" class="pc-input" :min="addDays(today(), 1)" />
      </label>
      <button v-if="date" type="button" class="pc-chip" @click="date = ''">{{ t("roadmap.compare.ownDates") }}</button>
    </div>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <p v-if="busy" class="pc-hint" role="status">{{ t("common.loading") }}</p>

    <HTable v-if="columns.length > 0" class="compare">
      <template #head>
        <tr>
          <th />
          <th v-for="c in columns" :key="c.id" scope="col">
            <RouterLink v-if="c.name" :to="`/scenarios/${c.id}`" class="pc-name-link">{{ c.name }}</RouterLink>
            <template v-else>{{ t(`roadmap.compare.${c.id}`) }}</template>
            <div class="pc-muted">{{ formatDate(c.date, locale) }}</div>
          </th>
        </tr>
      </template>
      <tr v-for="row in ([['applications', 'applications'], ['high_risk_applications', 'highRisk']] as const)" :key="row[0]">
        <th scope="row">{{ t(`roadmap.compare.${row[1]}`) }}</th>
        <td v-for="c in columns" :key="c.id">
          <strong>{{ c[row[0]] }}</strong> <span class="pc-muted">{{ delta(c[row[0]], columns[0][row[0]]) }}</span>
        </td>
      </tr>
      <tr v-for="list in LISTS" :key="list.key">
        <th scope="row">{{ t(`roadmap.compare.${list.label}`) }}</th>
        <td v-for="c in columns" :key="c.id">
          <template v-if="c[list.key].length === 0">{{ t("roadmap.compare.none") }}</template>
          <details v-else :open="c[list.key].length <= 5">
            <summary>{{ c[list.key].length }}</summary>
            <ul>
              <li v-for="a in c[list.key]" :key="a.id">
                <RouterLink v-if="isLive(a)" :to="`/inventory/${a.id}`" class="pc-name-link">{{ a.name }}</RouterLink>
                <template v-else>{{ a.name }}</template>
              </li>
            </ul>
          </details>
        </td>
      </tr>
      <tr>
        <th scope="row">{{ t("roadmap.compare.conflicts") }}</th>
        <td v-for="c in columns" :key="c.id">
          <template v-if="c.conflicts.length === 0">{{ t("roadmap.compare.none") }}</template>
          <details v-else :open="c.conflicts.length <= 3">
            <summary>{{ c.conflicts.length }}</summary>
            <ConflictList :conflicts="c.conflicts" />
          </details>
        </td>
      </tr>
      <tr v-for="(kpi, i) in columns[0].kpis" :key="kpi.key">
        <th scope="row">{{ kpi.name }}</th>
        <td v-for="c in columns" :key="c.id">
          <HTag :label="kpiValue(c.kpis[i])" :color="COLORS[c.kpis[i].status] ?? 'neutral'" />
          <span class="pc-muted compare__delta">{{ delta(c.kpis[i].value, kpi.value) }}</span>
        </td>
      </tr>
    </HTable>
  </div>
</template>

<style scoped lang="scss">
.compare {
  &__date {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    color: var(--muted);
    font-size: 0.875rem;

    input {
      width: auto;
    }
  }

  td,
  th {
    min-width: 11rem;
    vertical-align: top;
  }

  tbody th {
    border-top: 1px solid var(--border-subtle);
    font-size: 0.8125rem;
    letter-spacing: 0;
    text-transform: none;
  }

  &__delta {
    margin-left: 0.4rem;
  }

  ul {
    margin: 0.3rem 0 0;
    padding: 0;
    list-style: none;
  }

  summary {
    cursor: pointer;
  }
}
</style>
