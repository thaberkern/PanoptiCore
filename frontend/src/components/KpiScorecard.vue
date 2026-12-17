<script setup lang="ts">
import { OnyxButton, OnyxCard, OnyxHeadline, OnyxLink } from "sit-onyx";
import { computed, onMounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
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

const TOPIC_META: Record<string, { label: string; order: number }> = {
  strategy: { label: "Strategy & Modernization", order: 1 },
  lifecycle: { label: "Lifecycle & Risk", order: 2 },
  governance: { label: "Governance & Data Quality", order: 3 },
  portfolio: { label: "Portfolio Efficiency", order: 4 },
  arm: { label: "ARM & Interfaces", order: 5 },
  custom: { label: "Custom Metrics", order: 6 },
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
        label: TOPIC_META[key]?.label ?? key.charAt(0).toUpperCase() + key.slice(1),
        items,
        counts,
      };
    });
});

function toggleStatusFilter(status: KPIStatus) {
  activeStatusFilter.value = activeStatusFilter.value === status ? "" : status;
}

function topicLabel(cat: string): string {
  return TOPIC_META[cat]?.label ?? cat;
}

function statusTitle(status: KPIStatus): string {
  switch (status) {
    case "green":
      return "On Target";
    case "yellow":
      return "Warning";
    case "red":
      return "Off Target";
    default:
      return "No Data";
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
  router.push(`/components/${tile.component_id}`);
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
    errorMessage.value = err instanceof Error ? err.message : "Failed to load KPI landscape";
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
    errorMessage.value = err instanceof Error ? err.message : "Failed to load KPIs";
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
    statusMessage.value = `Recorded ${res.total} KPI snapshots.`;
    await loadEvaluations();
    if (viewMode.value === "heatmap") {
      await loadLandscape();
    }
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to record snapshot";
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
    <div class="kpi-scorecard__header">
      <div class="kpi-scorecard__title-row">
        <OnyxHeadline is="h2">EAM KPI Scorecard</OnyxHeadline>
        <div class="kpi-scorecard__summary" role="group" aria-label="Filter by status">
          <button
            type="button"
            class="kpi-filter-pill kpi-filter-pill--green"
            :class="{ 'kpi-filter-pill--active': activeStatusFilter === 'green' }"
            :aria-pressed="activeStatusFilter === 'green'"
            @click="toggleStatusFilter('green')"
          >
            ✓ On Target ({{ summaryCounts.green }})
          </button>
          <button
            type="button"
            class="kpi-filter-pill kpi-filter-pill--yellow"
            :class="{ 'kpi-filter-pill--active': activeStatusFilter === 'yellow' }"
            :aria-pressed="activeStatusFilter === 'yellow'"
            @click="toggleStatusFilter('yellow')"
          >
            ⚠ Warning ({{ summaryCounts.yellow }})
          </button>
          <button
            type="button"
            class="kpi-filter-pill kpi-filter-pill--red"
            :class="{ 'kpi-filter-pill--active': activeStatusFilter === 'red' }"
            :aria-pressed="activeStatusFilter === 'red'"
            @click="toggleStatusFilter('red')"
          >
            ✗ Off Target ({{ summaryCounts.red }})
          </button>
          <button
            v-if="summaryCounts.no_data > 0"
            type="button"
            class="kpi-filter-pill kpi-filter-pill--no_data"
            :class="{ 'kpi-filter-pill--active': activeStatusFilter === 'no_data' }"
            :aria-pressed="activeStatusFilter === 'no_data'"
            @click="toggleStatusFilter('no_data')"
          >
            — No Data ({{ summaryCounts.no_data }})
          </button>
        </div>
      </div>

      <div class="kpi-scorecard__controls">
        <div class="kpi-view-toggle" role="group" aria-label="Scorecard display mode">
          <button
            type="button"
            class="kpi-view-toggle__btn"
            :class="{ 'kpi-view-toggle__btn--active': viewMode === 'rows' }"
            @click="viewMode = 'rows'"
          >
            Rows
          </button>
          <button
            type="button"
            class="kpi-view-toggle__btn"
            :class="{ 'kpi-view-toggle__btn--active': viewMode === 'heatmap' }"
            @click="viewMode = 'heatmap'"
          >
            Landscape Heatmap
          </button>
        </div>

        <template v-if="viewMode === 'rows'">
          <select v-model="scopeType" class="kpi-select" aria-label="KPI Scope">
            <option value="global">Global</option>
            <option value="domain">Domain</option>
            <option value="capability">Capability</option>
            <option value="team">Team</option>
          </select>

          <select
            v-if="scopeType !== 'global'"
            v-model="scopeId"
            class="kpi-select"
            aria-label="Scope Entity"
          >
            <option v-for="c in scopeCandidates" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select>

          <select v-model="selectedCategory" class="kpi-select" aria-label="KPI Topic">
            <option value="">All Topics</option>
            <option v-for="cat in categories" :key="cat" :value="cat">{{ topicLabel(cat) }}</option>
          </select>
        </template>

        <template v-else>
          <select v-model="landscapeEntryType" class="kpi-select" aria-label="Landscape Hierarchy">
            <option value="capability">Hierarchy: Capabilities (L1..Lx → Product → App)</option>
            <option value="domain">Hierarchy: Domains (Domain → Product → App)</option>
          </select>

          <select v-model="heatmapKpiId" class="kpi-select" aria-label="Heatmap KPI Metric">
            <option v-for="e in evaluations" :key="e.kpi_id" :value="e.kpi_id">
              KPI: {{ e.name }}
            </option>
          </select>
        </template>

        <OnyxButton
          v-if="canManageKPIs"
          label="Snapshot"
          mode="outline"
          density="compact"
          :loading="recording"
          @click="recordSnapshotNow"
        />
      </div>
    </div>

    <p v-if="statusMessage" class="kpi-msg kpi-msg--ok">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="kpi-msg kpi-msg--err">{{ errorMessage }}</p>

    <!-- 1. Compact Topic-Grouped Rows View -->
    <template v-if="viewMode === 'rows'">
      <p v-if="loading && evaluations.length === 0" class="kpi-scorecard__subtitle">Loading KPIs…</p>
      <p v-else-if="topicGroups.length === 0" class="kpi-scorecard__subtitle">
        No KPIs match the active filter.
        <button type="button" class="kpi-reset-link" @click="activeStatusFilter = ''">Reset filter</button>
      </p>

      <div class="kpi-topics">
        <OnyxCard v-for="group in topicGroups" :key="group.key" class="kpi-topic-card">
          <div class="kpi-topic-card__header">
            <OnyxHeadline is="h3">{{ group.label }}</OnyxHeadline>
            <div class="kpi-topic-card__pills">
              <span v-if="group.counts.green > 0" class="kpi-pill kpi-pill--green">
                {{ group.counts.green }} ✓
              </span>
              <span v-if="group.counts.yellow > 0" class="kpi-pill kpi-pill--yellow">
                {{ group.counts.yellow }} ⚠
              </span>
              <span v-if="group.counts.red > 0" class="kpi-pill kpi-pill--red">
                {{ group.counts.red }} ✗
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
                      <template v-else>{{ item.denominator_count }} items</template>
                      <template v-if="item.units_to_target > 0">
                        · <span class="kpi-row__gap">{{ item.units_to_target }} open</span>
                      </template>
                      <template v-if="item.target_date"> · {{ item.target_date }}</template>
                    </span>
                  </div>
                </div>

                <div
                  class="kpi-bar"
                  :title="`Actual vs. Target (${formatTargetLabel(item.target_value, item.unit, item.direction)})`"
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
                    :title="`Show ${item.violating_components.length} violating components`"
                    @click="toggleViolations(item.kpi_id)"
                  >
                    ! {{ item.violating_components.length }}
                  </button>
                  <button
                    type="button"
                    class="kpi-icon-btn"
                    title="Open in Inventory"
                    @click="openInInventory(item)"
                  >
                    ↗
                  </button>
                </div>
              </div>

              <ul
                v-if="expandedViolations[item.kpi_id] && item.violating_components?.length"
                class="kpi-row__violations"
              >
                <li v-for="v in item.violating_components.slice(0, 8)" :key="v.component_id">
                  <OnyxLink :href="`/components/${v.component_id}`">{{ v.name }}</OnyxLink>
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
            {{ landscapeEntryType === "domain" ? "All Domains" : "Capabilities (L1)" }}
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
          label="↑ Level Up"
          mode="outline"
          density="compact"
          @click="ascendOneLevel"
        />
      </div>

      <p v-if="landscapeData?.kpi" class="kpi-landscape__kpi-desc">
        <strong>{{ landscapeData.kpi.name }}:</strong> {{ landscapeData.kpi.description }}
      </p>

      <p v-if="landscapeLoading" class="kpi-scorecard__subtitle">Loading landscape heatmap…</p>
      <p v-else-if="visibleLandscapeTiles.length === 0" class="kpi-scorecard__subtitle">
        No landscape elements at this level match the active filter.
        <button
          v-if="activeStatusFilter"
          type="button"
          class="kpi-reset-link"
          @click="activeStatusFilter = ''"
        >
          Reset filter
        </button>
      </p>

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
          :title="tile.child_count > 0 ? `Drill down into ${tile.name}` : `Open ${tile.name} Fact Sheet`"
          @click="drillDownTile(tile)"
          @keydown.enter.prevent="drillDownTile(tile)"
        >
          <div class="kpi-tile__top">
            <span class="kpi-tile__level">{{ tile.level_label }}</span>
            <OnyxLink
              :href="`/components/${tile.component_id}`"
              class="kpi-tile__ext"
              title="Open Fact Sheet"
              @click.stop
            >
              ↗
            </OnyxLink>
          </div>

          <div class="kpi-tile__name">{{ tile.name }}</div>

          <div class="kpi-tile__actual">
            {{ formatMetricValue(tile.actual_value, landscapeData?.kpi.unit ?? "percent") }}
          </div>

          <div class="kpi-tile__bottom">
            <span>
              Target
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
              {{ tile.units_to_target }} open
            </span>
            <span v-else class="kpi-tile__badge">{{ statusTitle(tile.status) }}</span>

            <span v-if="tile.child_count > 0" class="kpi-tile__drill">
              {{ tile.child_count }} {{ tile.child_type_hint || "children" }} →
            </span>
            <span v-else class="kpi-tile__drill">Fact Sheet ↗</span>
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
  gap: var(--onyx-spacing-sm);

  &__header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--onyx-spacing-sm);
  }

  &__title-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--onyx-spacing-sm);
  }

  &__summary {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
  }

  &__subtitle {
    margin: 0;
    color: var(--onyx-color-text-icons-neutral-medium);
    font-size: 0.85rem;
  }

  &__controls {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--onyx-spacing-xs);
  }
}

.kpi-filter-pill {
  border: 1px solid transparent;
  border-radius: 999px;
  padding: 0.2rem 0.6rem;
  font-size: 0.78rem;
  font-weight: 600;
  cursor: pointer;
  transition: transform 0.12s ease, box-shadow 0.12s ease, border-color 0.12s ease;

  &:hover {
    transform: translateY(-1px);
  }

  &--green {
    background: var(--onyx-color-base-success-200);
    color: var(--onyx-color-text-icons-success-intense);
  }
  &--yellow {
    background: var(--onyx-color-base-warning-200);
    color: var(--onyx-color-text-icons-warning-intense);
  }
  &--red {
    background: var(--onyx-color-base-danger-200);
    color: var(--onyx-color-text-icons-danger-intense);
  }
  &--no_data {
    background: var(--onyx-color-base-neutral-200);
    color: var(--onyx-color-text-icons-neutral-intense);
  }

  &--active {
    border-color: currentColor;
    box-shadow: 0 0 0 2px color-mix(in srgb, currentColor 25%, transparent);
  }
}

.kpi-view-toggle {
  display: inline-flex;
  border: 1px solid var(--onyx-color-component-border-neutral);
  border-radius: var(--onyx-radius-sm);
  overflow: hidden;

  &__btn {
    border: none;
    background: var(--onyx-color-base-background-blank);
    color: var(--onyx-color-text-icons-neutral-medium);
    padding: 0.3rem 0.6rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;

    &--active {
      background: var(--onyx-color-base-primary-500);
      color: var(--onyx-color-text-icons-neutral-inverted);
    }
  }
}

.kpi-reset-link {
  border: none;
  background: none;
  color: var(--onyx-color-text-icons-primary-intense);
  text-decoration: underline;
  cursor: pointer;
  font-size: inherit;
  padding: 0 0.25rem;
}

.kpi-select {
  padding: 0.3rem 0.55rem;
  border-radius: var(--onyx-radius-sm);
  border: 1px solid var(--onyx-color-component-border-neutral);
  background: var(--onyx-color-base-background-blank);
  color: var(--onyx-color-text-icons-neutral-intense);
  font-size: 0.825rem;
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
  padding: 0.1rem 0.4rem;
  border-radius: 999px;

  &--green {
    background: var(--onyx-color-base-success-200);
    color: var(--onyx-color-text-icons-success-intense);
  }
  &--yellow {
    background: var(--onyx-color-base-warning-200);
    color: var(--onyx-color-text-icons-warning-intense);
  }
  &--red {
    background: var(--onyx-color-base-danger-200);
    color: var(--onyx-color-text-icons-danger-intense);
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
