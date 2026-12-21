<script setup lang="ts">
import { OnyxButton, OnyxCard, OnyxHeadline } from "sit-onyx";
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";
import {
  apiClient,
  type ComponentDTO,
  type KPIEvaluationDTO,
  type KPILandscapeResponseDTO,
  type KPILandscapeTileDTO,
  type KPIScopeType,
  type KPIStatus,
} from "@/api/client";
import { useAuthStore } from "@/stores/auth";

const authStore = useAuthStore();
const router = useRouter();
const { t } = useI18n();

const scopeType = ref<KPIScopeType>("global");
const scopeId = ref("");
const selectedCategory = ref("");
const activeStatusFilter = ref<KPIStatus | "">("");
const viewMode = ref<"rows" | "heatmap">("rows");

// Landscape Heatmap state
const heatmapKpiId = ref("");
const landscapeEntryType = ref<"capability" | "domain">("capability");
const landscapeParentId = ref("");
const landscapeLoading = ref(false);
const landscapeData = ref<KPILandscapeResponseDTO | null>(null);

const loading = ref(false);
const recording = ref(false);
const errorMessage = ref("");
const statusMessage = ref("");
const evaluations = ref<KPIEvaluationDTO[]>([]);
const scopeCandidates = ref<ComponentDTO[]>([]);
const expandedViolations = ref<Record<string, boolean>>({});

const TOPIC_META: Record<string, { order: number }> = {
  strategy: { order: 1 },
  lifecycle: { order: 2 },
  governance: { order: 3 },
  portfolio: { order: 4 },
  arm: { order: 5 },
  custom: { order: 6 },
};

const canManageKPIs = computed(() => {
  const roles = authStore.principal?.roles ?? [];
  return roles.includes("Admin") || roles.includes("Architect");
});

const categories = computed(() => {
  const set = new Set<string>();
  for (const e of evaluations.value) set.add(e.category);
  return Array.from(set).sort(
    (a, b) => (TOPIC_META[a]?.order ?? 99) - (TOPIC_META[b]?.order ?? 99),
  );
});

// Evaluations filtered by selected topic (used for Rows view pill counts)
const topicFilteredEvaluations = computed(() => {
  if (!selectedCategory.value) return evaluations.value;
  return evaluations.value.filter((e) => e.category === selectedCategory.value);
});

const summaryCounts = computed(() => {
  const counts = { green: 0, yellow: 0, red: 0, no_data: 0 };
  if (viewMode.value === "heatmap") {
    for (const tile of landscapeData.value?.items ?? []) {
      counts[tile.status] += 1;
    }
    return counts;
  }
  for (const e of topicFilteredEvaluations.value) {
    counts[e.status] += 1;
  }
  return counts;
});

const statusFilterOptions = computed<KPIStatus[]>(() => {
  const base: KPIStatus[] = ["green", "yellow", "red"];
  return summaryCounts.value.no_data > 0 ? [...base, "no_data"] : base;
});

const visibleEvaluations = computed(() => {
  if (!activeStatusFilter.value) return topicFilteredEvaluations.value;
  return topicFilteredEvaluations.value.filter((e) => e.status === activeStatusFilter.value);
});

const visibleLandscapeTiles = computed(() => {
  const items = landscapeData.value?.items ?? [];
  if (!activeStatusFilter.value) return items;
  return items.filter((t) => t.status === activeStatusFilter.value);
});

const topicGroups = computed(() => {
  const map = new Map<string, KPIEvaluationDTO[]>();
  for (const e of visibleEvaluations.value) {
    const list = map.get(e.category) ?? [];
    list.push(e);
    map.set(e.category, list);
  }
  return Array.from(map.entries())
    .sort(([a], [b]) => (TOPIC_META[a]?.order ?? 99) - (TOPIC_META[b]?.order ?? 99))
    .map(([key, items]) => {
      const counts = { green: 0, yellow: 0, red: 0, no_data: 0 };
      for (const item of items) counts[item.status] += 1;
      return {
        key,
        label: TOPIC_META[key] ? topicLabel(key) : key.charAt(0).toUpperCase() + key.slice(1),
        items,
        counts,
      };
    });
});

function toggleStatusFilter(status: KPIStatus) {
  activeStatusFilter.value = activeStatusFilter.value === status ? "" : status;
}

function topicLabel(cat: string): string {
  return TOPIC_META[cat] ? t(`kpi.topics.${cat}`) : cat;
}

function statusTitle(status: KPIStatus): string {
  switch (status) {
    case "green":
      return t("kpi.status.green");
    case "yellow":
      return t("kpi.status.yellow");
    case "red":
      return t("kpi.status.red");
    default:
      return t("kpi.status.no_data");
  }
}

function formatMetricValue(val: number | null, unit: string): string {
  if (val === null || val === undefined) return "—";
  if (unit === "percent") return `${val.toFixed(1)}%`;
  if (unit === "count") return String(Math.round(val));
  return val.toFixed(1);
}

function formatTargetLabel(targetVal: number, unit: string, direction: string): string {
  const op = direction === "higher_is_better" ? "≥" : "≤";
  return `${op} ${formatMetricValue(targetVal, unit)}`;
}

function barWidthFor(actual: number | null, targetVal: number, unit: string): number {
  if (actual === null) return 0;
  if (unit === "percent") return Math.max(0, Math.min(100, actual));
  const maxRef = Math.max(targetVal * 2, actual, 1);
  return Math.max(0, Math.min(100, (actual / maxRef) * 100));
}

function targetMarkerLeftFor(actual: number | null, targetVal: number, unit: string): number {
  if (unit === "percent") return Math.max(0, Math.min(100, targetVal));
  const maxRef = Math.max(targetVal * 2, actual ?? 0, 1);
  return Math.max(0, Math.min(100, (targetVal / maxRef) * 100));
}

function toggleViolations(id: string) {
  expandedViolations.value[id] = !expandedViolations.value[id];
}

function openInInventory(e: KPIEvaluationDTO) {
  const nonMetaRules = (e.base_filter?.rules ?? []).filter((r) => !r.field.startsWith("meta:"));
  if (nonMetaRules.length > 0) {
    const encoded = encodeURIComponent(
      JSON.stringify({ combinator: e.base_filter.combinator || "AND", rules: nonMetaRules }),
    );
    router.push({ path: "/inventory", query: { filter: encoded } });
    return;
  }
  router.push({ path: "/inventory" });
}

function drillDownTile(tile: KPILandscapeTileDTO) {
  if (tile.child_count > 0) {
    landscapeParentId.value = tile.component_id;
    return;
  }
  router.push(`/inventory/${tile.component_id}`);
}

function ascendOneLevel() {
  const crumbs = landscapeData.value?.breadcrumbs ?? [];
  if (crumbs.length <= 1) {
    landscapeParentId.value = "";
    return;
  }
  landscapeParentId.value = crumbs[crumbs.length - 2].id;
}

function jumpToBreadcrumb(id: string) {
  landscapeParentId.value = id;
}

async function loadLandscape() {
  if (!authStore.accessToken || !heatmapKpiId.value) return;
  landscapeLoading.value = true;
  errorMessage.value = "";
  try {
    landscapeData.value = await apiClient.getKPILandscape(authStore.accessToken, heatmapKpiId.value, {
      entry_type: landscapeEntryType.value,
      parent_id: landscapeParentId.value || undefined,
    });
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("kpi.errors.landscape");
  } finally {
    landscapeLoading.value = false;
  }
}

async function loadScopeCandidates() {
  if (!authStore.accessToken || scopeType.value === "global") {
    scopeCandidates.value = [];
    scopeId.value = "";
    return;
  }
  const typeMap: Record<Exclude<KPIScopeType, "global">, string> = {
    capability: "Capability",
    domain: "Domain",
    team: "Team",
  };
  try {
    const page = await apiClient.listComponents(authStore.accessToken, {
      type: typeMap[scopeType.value],
      limit: 200,
    });
    scopeCandidates.value = page.items;
    if (page.items.length > 0 && !page.items.some((c) => c.id === scopeId.value)) {
      scopeId.value = page.items[0].id;
    }
  } catch {
    scopeCandidates.value = [];
  }
}

async function loadEvaluations() {
  if (!authStore.accessToken) return;
  if (scopeType.value !== "global" && !scopeId.value) return;
  loading.value = true;
  errorMessage.value = "";
  try {
    const res = await apiClient.evaluateKPIs(authStore.accessToken, {
      scope_type: scopeType.value,
      scope_id: scopeType.value === "global" ? undefined : scopeId.value,
      includeViolations: true,
    });
    evaluations.value = res.items;
    if (!heatmapKpiId.value && res.items.length > 0) {
      heatmapKpiId.value = res.items[0].kpi_id;
    }
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("kpi.errors.load");
  } finally {
    loading.value = false;
  }
}

async function recordSnapshotNow() {
  if (!authStore.accessToken) return;
  recording.value = true;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    const res = await apiClient.recordKPISnapshots(
      authStore.accessToken,
      scopeType.value,
      scopeType.value === "global" ? undefined : scopeId.value,
    );
    statusMessage.value = t("kpi.snapshotRecorded", { count: res.total });
    await loadEvaluations();
    if (viewMode.value === "heatmap") {
      await loadLandscape();
    }
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("kpi.errors.snapshot");
  } finally {
    recording.value = false;
  }
}

watch(scopeType, async () => {
  await loadScopeCandidates();
  await loadEvaluations();
});

watch(scopeId, async () => {
  if (scopeType.value !== "global" && scopeId.value) {
    await loadEvaluations();
  }
});

watch(viewMode, (mode) => {
  if (mode === "heatmap") {
    loadLandscape();
  }
});

watch(heatmapKpiId, () => {
  if (viewMode.value === "heatmap") {
    loadLandscape();
  }
});

watch(landscapeEntryType, () => {
  landscapeParentId.value = "";
  if (viewMode.value === "heatmap") {
    loadLandscape();
  }
});

watch(landscapeParentId, () => {
  if (viewMode.value === "heatmap") {
    loadLandscape();
  }
});

onMounted(() => {
  loadEvaluations();
});
</script>

<template>
  <section class="kpi-scorecard">
    <div class="pc-section__head kpi-scorecard__header">
      <OnyxHeadline is="h2">{{ t("kpi.title") }}</OnyxHeadline>
      <div class="pc-seg" role="group" :aria-label="t('kpi.viewMode')">
        <button
          type="button"
          class="pc-seg__btn"
          :aria-pressed="viewMode === 'rows'"
          @click="viewMode = 'rows'"
        >
          {{ t("kpi.viewRows") }}
        </button>
        <button
          type="button"
          class="pc-seg__btn"
          :aria-pressed="viewMode === 'heatmap'"
          @click="viewMode = 'heatmap'"
        >
          {{ t("kpi.viewHeatmap") }}
        </button>
      </div>
    </div>

    <div class="pc-toolbar">

      <template v-if="viewMode === 'rows'">
        <select v-model="scopeType" :aria-label="t('kpi.scope')">
          <option value="global">{{ t("kpi.scopes.global") }}</option>
          <option value="domain">{{ t("kpi.scopes.domain") }}</option>
          <option value="capability">{{ t("kpi.scopes.capability") }}</option>
          <option value="team">{{ t("kpi.scopes.team") }}</option>
        </select>

        <select v-if="scopeType !== 'global'" v-model="scopeId" :aria-label="t('kpi.scopeEntity')">
          <option v-for="c in scopeCandidates" :key="c.id" :value="c.id">{{ c.name }}</option>
        </select>

        <select v-model="selectedCategory" :aria-label="t('kpi.topic')">
          <option value="">{{ t("kpi.allTopics") }}</option>
          <option v-for="cat in categories" :key="cat" :value="cat">{{ topicLabel(cat) }}</option>
        </select>
      </template>

      <template v-else>
        <select v-model="landscapeEntryType" :aria-label="t('kpi.hierarchy')">
          <option value="capability">{{ t("kpi.hierarchyCapability") }}</option>
          <option value="domain">{{ t("kpi.hierarchyDomain") }}</option>
        </select>

        <select v-model="heatmapKpiId" :aria-label="t('kpi.metric')">
          <option v-for="e in evaluations" :key="e.kpi_id" :value="e.kpi_id">
            {{ e.name }}
          </option>
        </select>
      </template>

      <span class="pc-toolbar__spacer" />

      <OnyxButton
        v-if="canManageKPIs"
        :label="t('kpi.snapshot')"
        mode="outline"
        :loading="recording"
        @click="recordSnapshotNow"
      />
    </div>

      <div class="pc-chips" role="group" :aria-label="t('kpi.filterByStatus')">
        <button
          v-for="st in statusFilterOptions"
          :key="st"
          type="button"
          class="pc-chip kpi-status-chip"
          :class="[`kpi-status-chip--${st}`, { 'is-active': activeStatusFilter === st }]"
          :aria-pressed="activeStatusFilter === st"
          @click="toggleStatusFilter(st)"
        >
          <span class="kpi-dot" :class="`kpi-dot--${st}`" />
          {{ statusTitle(st) }}
          <span class="pc-chip__count">{{ summaryCounts[st] }}</span>
        </button>
      </div>

    <p v-if="statusMessage" class="pc-alert pc-alert--ok">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="pc-alert pc-alert--err">{{ errorMessage }}</p>

    <!-- 1. Compact Topic-Grouped Rows View -->
    <template v-if="viewMode === 'rows'">
      <p v-if="loading && evaluations.length === 0" class="pc-hint">{{ t("kpi.loading") }}</p>
      <div v-else-if="topicGroups.length === 0" class="pc-empty">
        <p class="pc-empty__title">{{ t("kpi.emptyFiltered") }}</p>
        <button type="button" class="pc-chip" @click="activeStatusFilter = ''">{{ t("kpi.resetFilter") }}</button>
      </div>

      <div class="kpi-topics">
        <OnyxCard v-for="group in topicGroups" :key="group.key" class="kpi-topic-card">
          <div class="kpi-topic-card__header">
            <OnyxHeadline is="h3">{{ group.label }}</OnyxHeadline>
            <div class="kpi-topic-card__pills">
              <span v-if="group.counts.green > 0" class="kpi-pill" :title="statusTitle('green')">
                <span class="kpi-dot kpi-dot--green" />{{ group.counts.green }}
              </span>
              <span v-if="group.counts.yellow > 0" class="kpi-pill" :title="statusTitle('yellow')">
                <span class="kpi-dot kpi-dot--yellow" />{{ group.counts.yellow }}
              </span>
              <span v-if="group.counts.red > 0" class="kpi-pill" :title="statusTitle('red')">
                <span class="kpi-dot kpi-dot--red" />{{ group.counts.red }}
              </span>
            </div>
          </div>

          <div class="kpi-rows">
            <div v-for="item in group.items" :key="item.kpi_id" class="kpi-row-wrap">
              <div class="kpi-row" :title="item.description">
                <div class="kpi-row__info">
                  <span
                    class="kpi-dot"
                    :class="`kpi-dot--${item.status}`"
                    :title="statusTitle(item.status)"
                  />
                  <div class="kpi-row__labels">
                    <span class="kpi-row__name">{{ item.name }}</span>
                    <span class="kpi-row__sub">
                      <template v-if="item.calculation_type === 'ratio_pct'">
                        {{ item.numerator_count }}/{{ item.denominator_count }}
                      </template>
                      <template v-else>{{ t("kpi.items", { count: item.denominator_count }) }}</template>
                      <template v-if="item.units_to_target > 0">
                        · <span class="kpi-row__gap">{{ t("kpi.open", { count: item.units_to_target }) }}</span>
                      </template>
                      <template v-if="item.target_date"> · {{ item.target_date }}</template>
                    </span>
                  </div>
                </div>

                <div
                  class="kpi-bar"
                  :title="t('kpi.actualVsTarget', { target: formatTargetLabel(item.target_value, item.unit, item.direction) })"
                >
                  <div
                    class="kpi-bar__fill"
                    :class="`kpi-bar__fill--${item.status}`"
                    :style="{ width: `${barWidthFor(item.actual_value, item.target_value, item.unit)}%` }"
                  />
                  <div
                    class="kpi-bar__target"
                    :style="{ left: `${targetMarkerLeftFor(item.actual_value, item.target_value, item.unit)}%` }"
                  />
                </div>

                <div class="kpi-row__values">
                  <span class="kpi-row__actual">{{ formatMetricValue(item.actual_value, item.unit) }}</span>
                  <span class="kpi-row__target">
                    {{ formatTargetLabel(item.target_value, item.unit, item.direction) }}
                    <span
                      v-if="item.trend_delta !== null && item.trend_delta !== undefined"
                      class="kpi-row__trend"
                    >
                      ({{ item.trend_delta >= 0 ? "+" : "" }}{{ item.trend_delta }}{{ item.unit === "percent" ? "%" : "" }})
                    </span>
                  </span>
                </div>

                <div class="kpi-row__actions">
                  <button
                    v-if="item.violating_components && item.violating_components.length > 0"
                    type="button"
                    class="kpi-icon-btn kpi-icon-btn--warn"
                    :class="{ 'is-open': expandedViolations[item.kpi_id] }"
                    :title="t('kpi.showViolations', { count: item.violating_components.length })"
                    :aria-expanded="!!expandedViolations[item.kpi_id]"
                    @click="toggleViolations(item.kpi_id)"
                  >
                    {{ item.violating_components.length }}
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9" /></svg>
                  </button>
                  <button
                    type="button"
                    class="kpi-icon-btn"
                    :title="t('kpi.openInInventory')"
                    :aria-label="t('kpi.openInInventory')"
                    @click="openInInventory(item)"
                  >
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M7 17 17 7" /><path d="M8 7h9v9" /></svg>
                  </button>
                </div>
              </div>

              <ul
                v-if="expandedViolations[item.kpi_id] && item.violating_components?.length"
                class="kpi-row__violations"
              >
                <li v-for="v in item.violating_components.slice(0, 8)" :key="v.component_id">
                  <RouterLink :to="`/inventory/${v.component_id}`" class="pc-name-link">{{ v.name }}</RouterLink>
                  <span class="kpi-row__vtype">{{ v.type }} · {{ v.lifecycle_phase }}</span>
                </li>
              </ul>
            </div>
          </div>
        </OnyxCard>
      </div>
    </template>

    <!-- 2. System Landscape KPI Heatmap with Bidirectional Drilldown & Rollup -->
    <OnyxCard v-else class="kpi-landscape-card">
      <div class="kpi-landscape__bar">
        <div class="kpi-breadcrumbs">
          <button
            type="button"
            class="kpi-crumb"
            :class="{ 'kpi-crumb--current': !landscapeParentId }"
            @click="jumpToBreadcrumb('')"
          >
            {{ landscapeEntryType === "domain" ? t("kpi.allDomains") : t("kpi.capabilitiesL1") }}
          </button>

          <template v-for="(crumb, idx) in landscapeData?.breadcrumbs ?? []" :key="crumb.id">
            <span class="kpi-crumb__sep">›</span>
            <button
              type="button"
              class="kpi-crumb"
              :class="{ 'kpi-crumb--current': idx === (landscapeData?.breadcrumbs?.length ?? 0) - 1 }"
              @click="jumpToBreadcrumb(crumb.id)"
            >
              {{ crumb.name }}
              <span class="kpi-crumb__lvl">({{ crumb.level_label }})</span>
            </button>
          </template>
        </div>

        <OnyxButton
          v-if="landscapeParentId"
          :label="t('kpi.levelUp')"
          mode="outline"
          class="pc-btn-sm"
          @click="ascendOneLevel"
        />
      </div>

      <p v-if="landscapeData?.kpi" class="kpi-landscape__kpi-desc">
        <strong>{{ landscapeData.kpi.name }}:</strong> {{ landscapeData.kpi.description }}
      </p>

      <p v-if="landscapeLoading" class="pc-hint">{{ t("kpi.loadingLandscape") }}</p>
      <div v-else-if="visibleLandscapeTiles.length === 0" class="pc-empty">
        <p class="pc-empty__title">{{ t("kpi.emptyLandscape") }}</p>
        <button v-if="activeStatusFilter" type="button" class="pc-chip" @click="activeStatusFilter = ''">
          {{ t("kpi.resetFilter") }}
        </button>
      </div>

      <div v-else class="kpi-landscape-grid">
        <div
          v-for="tile in visibleLandscapeTiles"
          :key="tile.component_id"
          class="kpi-tile"
          :class="[
            `kpi-tile--${tile.status}`,
            { 'kpi-tile--clickable': tile.child_count > 0 },
          ]"
          role="button"
          tabindex="0"
          :title="tile.child_count > 0 ? t('kpi.drillInto', { name: tile.name }) : t('kpi.openFactSheetOf', { name: tile.name })"
          @click="drillDownTile(tile)"
          @keydown.enter.prevent="drillDownTile(tile)"
        >
          <div class="kpi-tile__top">
            <span class="kpi-tile__level">{{ tile.level_label }}</span>
            <RouterLink
              :to="`/inventory/${tile.component_id}`"
              class="kpi-tile__ext"
              :title="t('kpi.openFactSheet')"
              @click.stop
            >
              ↗
            </RouterLink>
          </div>

          <div class="kpi-tile__name">{{ tile.name }}</div>

          <div class="kpi-tile__actual">
            {{ formatMetricValue(tile.actual_value, landscapeData?.kpi.unit ?? "percent") }}
          </div>

          <div class="kpi-tile__bottom">
            <span>
              {{ t("kpi.target") }}
              {{
                formatTargetLabel(
                  tile.target_value,
                  landscapeData?.kpi.unit ?? "percent",
                  landscapeData?.kpi.direction ?? "higher_is_better",
                )
              }}
            </span>
            <span>{{ tile.numerator_count }}/{{ tile.denominator_count }}</span>
          </div>

          <div class="kpi-bar kpi-bar--tile">
            <div
              class="kpi-bar__fill"
              :class="`kpi-bar__fill--${tile.status}`"
              :style="{
                width: `${barWidthFor(tile.actual_value, tile.target_value, landscapeData?.kpi.unit ?? 'percent')}%`,
              }"
            />
            <div
              class="kpi-bar__target"
              :style="{
                left: `${targetMarkerLeftFor(tile.actual_value, tile.target_value, landscapeData?.kpi.unit ?? 'percent')}%`,
              }"
            />
          </div>

          <div class="kpi-tile__footer">
            <span v-if="tile.units_to_target > 0" class="kpi-tile__badge">
              {{ t("kpi.open", { count: tile.units_to_target }) }}
            </span>
            <span v-else class="kpi-tile__badge">{{ statusTitle(tile.status) }}</span>

            <span v-if="tile.child_count > 0" class="kpi-tile__drill">
              {{ tile.child_count }} {{ tile.child_type_hint || t("kpi.children") }} →
            </span>
            <span v-else class="kpi-tile__drill">{{ t("kpi.factSheet") }} ↗</span>
          </div>
        </div>
      </div>
    </OnyxCard>
  </section>
</template>

<style scoped lang="scss">
.kpi-scorecard {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.kpi-status-chip {
  .kpi-dot {
    width: 8px;
    height: 8px;
  }
}

.kpi-topics {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(26rem, 1fr));
  gap: var(--onyx-spacing-md);
}

.kpi-topic-card {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-xs);

  &__header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--onyx-spacing-xs);
    padding-bottom: var(--onyx-spacing-2xs);
    border-bottom: 1px solid var(--onyx-color-component-border-neutral);
  }

  &__pills {
    display: flex;
    gap: 0.35rem;
    font-size: 0.75rem;
    font-weight: 600;
  }
}

.kpi-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.05rem 0.45rem;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--muted);
  font-variant-numeric: tabular-nums;

  .kpi-dot {
    width: 7px;
    height: 7px;
  }
}

.kpi-rows {
  display: flex;
  flex-direction: column;
}

.kpi-row-wrap {
  border-bottom: 1px solid var(--onyx-color-component-border-neutral);

  &:last-child {
    border-bottom: none;
  }
}

.kpi-row {
  display: grid;
  grid-template-columns: minmax(10rem, 1fr) 5.5rem 6.2rem auto;
  align-items: center;
  gap: var(--onyx-spacing-sm);
  padding: 0.45rem 0;

  &__info {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-width: 0;
  }

  &__labels {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  &__name {
    font-size: 0.875rem;
    font-weight: 600;
    color: var(--onyx-color-text-icons-neutral-intense);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  &__sub {
    font-size: 0.75rem;
    color: var(--onyx-color-text-icons-neutral-medium);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  &__gap {
    color: var(--onyx-color-text-icons-warning-intense);
    font-weight: 600;
  }

  &__values {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    line-height: 1.2;
  }

  &__actual {
    font-size: 0.95rem;
    font-weight: 700;
    color: var(--onyx-color-text-icons-neutral-intense);
  }

  &__target {
    font-size: 0.72rem;
    color: var(--onyx-color-text-icons-neutral-medium);
    white-space: nowrap;
  }

  &__trend {
    font-weight: 600;
  }

  &__actions {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }

  &__violations {
    list-style: none;
    margin: 0 0 0.45rem 1rem;
    padding: 0.35rem 0.6rem;
    border-left: 2px solid var(--onyx-color-base-warning-500);
    background: var(--onyx-color-base-background-tinted);
    border-radius: 0 var(--onyx-radius-sm) var(--onyx-radius-sm) 0;
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    font-size: 0.78rem;

    li {
      display: flex;
      justify-content: space-between;
      gap: var(--onyx-spacing-xs);
    }
  }

  &__vtype {
    color: var(--onyx-color-text-icons-neutral-medium);
  }
}

.kpi-landscape-card {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-sm);
}

.kpi-landscape__bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--onyx-spacing-sm);
  padding-bottom: var(--onyx-spacing-xs);
  border-bottom: 1px solid var(--onyx-color-component-border-neutral);
}

.kpi-landscape__kpi-desc {
  margin: 0;
  font-size: 0.825rem;
  color: var(--onyx-color-text-icons-neutral-medium);
}

.kpi-breadcrumbs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem;
}

.kpi-crumb {
  border: none;
  background: none;
  padding: 0.15rem 0.35rem;
  border-radius: var(--onyx-radius-sm);
  font-size: 0.85rem;
  font-weight: 600;
  color: var(--onyx-color-text-icons-primary-intense);
  cursor: pointer;

  &:hover {
    background: var(--onyx-color-base-neutral-200);
  }

  &--current {
    color: var(--onyx-color-text-icons-neutral-intense);
    background: var(--onyx-color-base-neutral-200);
  }

  &__lvl {
    font-weight: 400;
    font-size: 0.78rem;
    color: var(--onyx-color-text-icons-neutral-medium);
  }

  &__sep {
    color: var(--onyx-color-text-icons-neutral-medium);
  }
}

.kpi-landscape-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr));
  gap: var(--onyx-spacing-sm);
}

.kpi-tile {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  padding: 0.75rem 0.85rem;
  border-radius: var(--onyx-radius-sm);
  border: 1.5px solid transparent;
  cursor: pointer;
  transition: transform 0.12s ease, box-shadow 0.12s ease;

  &:hover {
    transform: translateY(-2px);
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.08);
  }

  &--green {
    background: var(--onyx-color-base-success-100);
    border-color: var(--onyx-color-base-success-400);
    color: var(--onyx-color-text-icons-success-intense);
  }
  &--yellow {
    background: var(--onyx-color-base-warning-100);
    border-color: var(--onyx-color-base-warning-400);
    color: var(--onyx-color-text-icons-warning-intense);
  }
  &--red {
    background: var(--onyx-color-base-danger-100);
    border-color: var(--onyx-color-base-danger-400);
    color: var(--onyx-color-text-icons-danger-intense);
  }
  &--no_data {
    background: var(--onyx-color-base-neutral-100);
    border-color: var(--onyx-color-component-border-neutral);
    color: var(--onyx-color-text-icons-neutral-medium);
  }

  &__top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 0.35rem;
  }

  &__level {
    font-size: 0.68rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    opacity: 0.85;
  }

  &__ext {
    font-size: 0.85rem;
    text-decoration: none;
  }

  &__name {
    font-size: 0.92rem;
    font-weight: 700;
    line-height: 1.25;
  }

  &__actual {
    font-size: 1.55rem;
    font-weight: 800;
    line-height: 1.1;
  }

  &__bottom {
    display: flex;
    justify-content: space-between;
    font-size: 0.74rem;
    opacity: 0.9;
  }

  &__footer {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-top: 0.15rem;
    font-size: 0.72rem;
    font-weight: 600;
  }

  &__badge {
    padding: 0.05rem 0.35rem;
    border-radius: 999px;
    background: rgba(0, 0, 0, 0.08);
  }

  &__drill {
    opacity: 0.9;
  }
}

.kpi-dot {
  width: 0.55rem;
  height: 0.55rem;
  border-radius: 50%;
  flex-shrink: 0;

  &--green {
    background: var(--onyx-color-base-success-500);
  }
  &--yellow {
    background: var(--onyx-color-base-warning-500);
  }
  &--red {
    background: var(--onyx-color-base-danger-500);
  }
  &--no_data {
    background: var(--onyx-color-base-neutral-400);
  }
}

.kpi-bar {
  position: relative;
  height: 0.4rem;
  border-radius: 999px;
  background: var(--onyx-color-base-neutral-200);
  overflow: visible;

  &--tile {
    height: 0.3rem;
    background: rgba(0, 0, 0, 0.12);
  }

  &__fill {
    height: 100%;
    border-radius: 999px;
    transition: width 0.25s ease;

    &--green {
      background: var(--onyx-color-base-success-500);
    }
    &--yellow {
      background: var(--onyx-color-base-warning-500);
    }
    &--red {
      background: var(--onyx-color-base-danger-500);
    }
    &--no_data {
      background: var(--onyx-color-base-neutral-400);
    }
  }

  &__target {
    position: absolute;
    top: -3px;
    bottom: -3px;
    width: 2px;
    background: var(--onyx-color-text-icons-neutral-intense);
  }
}

.kpi-icon-btn {
  border: 1px solid var(--onyx-color-component-border-neutral);
  background: var(--onyx-color-base-background-blank);
  color: var(--onyx-color-text-icons-neutral-intense);
  border-radius: var(--onyx-radius-sm);
  padding: 0.15rem 0.4rem;
  font-size: 0.75rem;
  font-weight: 600;
  cursor: pointer;
  line-height: 1.2;

  &:hover {
    background: var(--onyx-color-base-neutral-200);
  }

  &--warn {
    border-color: var(--onyx-color-base-warning-500);
    color: var(--onyx-color-text-icons-warning-intense);
  }
}

.kpi-msg {
  margin: 0;
  font-size: 0.85rem;

  &--ok {
    color: var(--onyx-color-text-icons-success-intense);
  }
  &--err {
    color: var(--onyx-color-text-icons-danger-intense);
  }
}
</style>
