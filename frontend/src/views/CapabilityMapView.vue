<script setup lang="ts">
import { Background } from "@vue-flow/background";
import { Controls } from "@vue-flow/controls";
import { type Edge, type Node, VueFlow } from "@vue-flow/core";
import { OnyxPageLayout, OnyxTable, OnyxTag } from "sit-onyx";
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";
import {
  apiClient,
  type AdvancedFilterDTO,
  type AttributeDefinitionDTO,
  type CapabilityAnalyticsNodeDTO,
  type ElementTypeDTO,
  type MetaType,
} from "@/api/client";
import AdvancedFilterBar from "@/components/AdvancedFilterBar.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useAuthStore } from "@/stores/auth";

const { t } = useI18n();
const authStore = useAuthStore();
const router = useRouter();

type ViewMode = "nested" | "treemap" | "list" | "graph";
const VIEW_MODES: ViewMode[] = ["nested", "treemap", "list", "graph"];
const viewMode = ref<ViewMode>("nested");
const metric = ref("hosting_model");
const mineOnly = ref(false);
const searchQuery = ref("");
const advancedFilter = ref<AdvancedFilterDTO>({ combinator: "AND", rules: [] });
const metaTypes = ref<MetaType[]>([]);
const elementTypes = ref<ElementTypeDTO[]>([]);
const allAttributeDefs = ref<AttributeDefinitionDTO[]>([]);
const availableMetrics = ref<AttributeDefinitionDTO[]>([]);
const roots = ref<CapabilityAnalyticsNodeDTO[]>([]);
const breadcrumb = ref<{ id: string; name: string }[]>([]);
const errorMessage = ref("");

const currentRootId = computed(() => breadcrumb.value[breadcrumb.value.length - 1]?.id ?? "");

async function loadAnalytics() {
  if (!authStore.accessToken) return;
  errorMessage.value = "";
  try {
    if (metaTypes.value.length === 0) {
      const mm = await apiClient.getMetaModel(authStore.accessToken);
      metaTypes.value = mm.types;
      elementTypes.value = mm.element_types;
      allAttributeDefs.value = mm.attributes;
    }

    const res =
      advancedFilter.value.rules.length > 0
        ? await apiClient.postCapabilityAnalytics(authStore.accessToken, {
            root_id: currentRootId.value || undefined,
            metric: metric.value,
            mine: mineOnly.value && !currentRootId.value,
            filter: advancedFilter.value,
          })
        : await apiClient.getCapabilityAnalytics(authStore.accessToken, {
            root_id: currentRootId.value || undefined,
            metric: metric.value,
            mine: mineOnly.value && !currentRootId.value,
          });
    availableMetrics.value = res.available_metrics;
    roots.value = res.items;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("capabilities.loadFailed");
  }
}

function toggleMineOnly() {
  mineOnly.value = !mineOnly.value;
  breadcrumb.value = [];
  void loadAnalytics();
}

const PRESETS: { key: string; view: ViewMode; metric: string }[] = [
  { key: "presetCloud", view: "treemap", metric: "hosting_model" },
  { key: "presetEol", view: "treemap", metric: "lifecycle" },
  { key: "presetSourcing", view: "nested", metric: "sourcing" },
  { key: "presetCriticality", view: "treemap", metric: "business_criticality" },
];

function viewLabel(mode: ViewMode): string {
  return t(`capabilities.view${mode.charAt(0).toUpperCase()}${mode.slice(1)}`);
}

function applyPreset(targetView: ViewMode, targetMetric: string) {
  viewMode.value = targetView;
  metric.value = targetMetric;
  void loadAnalytics();
}

function drillDown(node: CapabilityAnalyticsNodeDTO) {
  if (breadcrumb.value[breadcrumb.value.length - 1]?.id === node.id) return;
  breadcrumb.value = [...breadcrumb.value, { id: node.id, name: node.name }];
  void loadAnalytics();
}

function jumpBreadcrumb(index: number) {
  if (index < 0) {
    breadcrumb.value = [];
  } else {
    breadcrumb.value = breadcrumb.value.slice(0, index + 1);
  }
  void loadAnalytics();
}

interface FlatRow {
  node: CapabilityAnalyticsNodeDTO;
  indent: number;
}

const flatRows = computed<FlatRow[]>(() => {
  const q = searchQuery.value.trim().toLowerCase();
  const rows: FlatRow[] = [];
  function walk(list: CapabilityAnalyticsNodeDTO[], indent: number) {
    for (const item of list) {
      const matches =
        !q ||
        item.name.toLowerCase().includes(q) ||
        item.description.toLowerCase().includes(q) ||
        item.rolled_up_applications.some((a) => a.name.toLowerCase().includes(q));
      if (matches) {
        rows.push({ node: item, indent });
      }
      walk(item.children, indent + 1);
    }
  }
  walk(roots.value, 0);
  return rows;
});

function nodeMatches(node: CapabilityAnalyticsNodeDTO, q: string): boolean {
  return (
    node.name.toLowerCase().includes(q) ||
    node.description.toLowerCase().includes(q) ||
    node.rolled_up_applications.some((a) => a.name.toLowerCase().includes(q)) ||
    node.children.some((c) => nodeMatches(c, q))
  );
}

/** Search applies to every view: keep nodes that match themselves or via a descendant/app. */
const visibleRoots = computed<CapabilityAnalyticsNodeDTO[]>(() => {
  const q = searchQuery.value.trim().toLowerCase();
  return q ? roots.value.filter((r) => nodeMatches(r, q)) : roots.value;
});

// Active tiles for Treemap (children of drilled-in root, or top-level roots)
const treemapTiles = computed<CapabilityAnalyticsNodeDTO[]>(() => {
  const q = searchQuery.value.trim().toLowerCase();
  const base =
    roots.value.length === 1 && roots.value[0].children.length > 0 ? roots.value[0].children : roots.value;
  return q ? base.filter((n) => nodeMatches(n, q)) : base;
});

function heatmapClass(node: CapabilityAnalyticsNodeDTO): string {
  if (node.rolled_up_app_count === 0) return "heat--neutral";
  if (metric.value === "hosting_model") {
    if (node.cloud_readiness_pct >= 80) return "heat--success";
    if (node.cloud_readiness_pct >= 40) return "heat--warning";
    return "heat--danger";
  }
  const dom = node.dominant_value.toLowerCase();
  if (dom.includes("cloud") || dom.includes("active") || dom === "make" || dom === "yes") {
    return "heat--success";
  }
  if (dom.includes("hybrid") || dom.includes("phaseout") || dom.includes("business")) {
    return "heat--warning";
  }
  if (dom.includes("onprem") || dom.includes("endoflife") || dom.includes("mission")) {
    return "heat--danger";
  }
  return "heat--info";
}

function formatBreakdown(breakdown: Record<string, number>): string {
  const entries = Object.entries(breakdown);
  if (entries.length === 0) return "—";
  return entries.map(([k, v]) => `${k}: ${v}`).join(" · ");
}

// Vue Flow Hierarchy Graph (Capability L1..LX -> Product -> Application)
const flowGraph = computed(() => {
  const flowNodes: Node[] = [];
  const flowEdges: Edge[] = [];
  const added = new Set<string>();

  let yOffset = 0;
  function visit(cap: CapabilityAnalyticsNodeDTO, col: number, parentId?: string) {
    const x = col * 280;
    const y = yOffset * 110;
    yOffset++;

    if (!added.has(cap.id)) {
      added.add(cap.id);
      flowNodes.push({
        id: cap.id,
        position: { x, y },
        data: {
          label: `${cap.name}\n[${cap.level_name} · ${cap.rolled_up_app_count} App(s)]`,
          entityId: cap.id,
        },
        style: {
          border: "2px solid var(--onyx-color-base-primary-500)",
          background: "var(--onyx-color-base-primary-100)",
          color: "var(--onyx-color-text-icons-neutral-intense)",
          borderRadius: "8px",
          padding: "8px 12px",
          width: "220px",
          fontSize: "0.82rem",
        },
      });
    }
    if (parentId) {
      flowEdges.push({ id: `e-${parentId}-${cap.id}`, source: parentId, target: cap.id });
    }

    for (const prod of cap.direct_products) {
      if (!added.has(prod.id)) {
        added.add(prod.id);
        flowNodes.push({
          id: prod.id,
          position: { x: (col + 1) * 280, y: yOffset * 110 },
          data: { label: `${prod.name}\n[Product]`, entityId: prod.id },
          style: {
            border: "2px solid var(--onyx-color-base-info-500)",
            background: "var(--onyx-color-base-info-100)",
            color: "var(--onyx-color-text-icons-neutral-intense)",
            borderRadius: "8px",
            padding: "8px 12px",
            width: "210px",
            fontSize: "0.82rem",
          },
        });
        yOffset++;
      }
      flowEdges.push({ id: `e-${cap.id}-${prod.id}`, source: cap.id, target: prod.id, label: "Product" });
    }

    for (const app of cap.direct_applications) {
      if (!added.has(app.id)) {
        added.add(app.id);
        const hm = String(app.attributes?.hosting_model ?? "");
        flowNodes.push({
          id: app.id,
          position: { x: (col + 2) * 280, y: yOffset * 110 },
          data: {
            label: `${app.name}\n[Application${hm ? ` · ${hm}` : ""}]`,
            entityId: app.id,
          },
          style: {
            border: "2px solid var(--onyx-color-base-success-500)",
            background: "var(--onyx-color-base-success-100)",
            color: "var(--onyx-color-text-icons-neutral-intense)",
            borderRadius: "8px",
            padding: "8px 12px",
            width: "210px",
            fontSize: "0.82rem",
          },
        });
        yOffset++;
      }
      flowEdges.push({ id: `e-${cap.id}-${app.id}`, source: cap.id, target: app.id, label: "App" });
    }

    for (const child of cap.children) {
      visit(child, col + 1, cap.id);
    }
  }

  for (const r of roots.value) {
    visit(r, 0);
  }
  return { nodes: flowNodes, edges: flowEdges };
});

function onFlowNodeClick(event: { node: Node }) {
  const id = event.node.data?.entityId;
  if (typeof id === "string" && id) {
    void router.push(`/inventory/${id}`);
  }
}

onMounted(loadAnalytics);
</script>

<template>
  <OnyxPageLayout>
    <div class="pc-page">
      <PageHeader :title="t('capabilities.title')" :subtitle="t('capabilities.subtitle')">
        <template v-if="breadcrumb.length > 0" #crumbs>
          <button type="button" class="cap-crumb" @click="jumpBreadcrumb(-1)">{{ t("capabilities.allLevels") }}</button>
          <template v-for="(crumb, idx) in breadcrumb" :key="crumb.id">
            <span aria-hidden="true">/</span>
            <button type="button" class="cap-crumb" :disabled="idx === breadcrumb.length - 1" @click="jumpBreadcrumb(idx)">
              {{ crumb.name }}
            </button>
          </template>
        </template>
        <template #actions>
          <div class="pc-seg" role="group" :aria-label="t('capabilities.viewLabel')">
            <button
              v-for="mode in VIEW_MODES"
              :key="mode"
              type="button"
              class="pc-seg__btn"
              :aria-pressed="viewMode === mode"
              @click="viewMode = mode"
            >
              {{ viewLabel(mode) }}
            </button>
          </div>
        </template>
      </PageHeader>

      <AdvancedFilterBar
        v-model="advancedFilter"
        scope="capabilities"
        :meta-types="metaTypes"
        :element-types="elementTypes"
        :attribute-defs="allAttributeDefs"
        @apply="loadAnalytics"
      >
        <template #leading>
          <div class="pc-search">
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="11" cy="11" r="8" />
              <line x1="21" y1="21" x2="16.65" y2="16.65" stroke-linecap="round" />
            </svg>
            <input
              v-model="searchQuery"
              type="search"
              :placeholder="t('capabilities.searchPlaceholder')"
              :aria-label="t('capabilities.searchLabel')"
            />
          </div>
          <select v-model="metric" :aria-label="t('capabilities.heatmapMetric')" :title="t('capabilities.heatmapMetric')" @change="loadAnalytics">
            <option value="hosting_model">{{ t("capabilities.metricHosting") }}</option>
            <option value="lifecycle">{{ t("capabilities.metricLifecycle") }}</option>
            <option v-for="m in availableMetrics.filter((a) => a.key !== 'hosting_model')" :key="m.key" :value="m.key">
              {{ m.label }}
            </option>
          </select>
        </template>
        <template #trailing>
          <button type="button" class="pc-chip" :class="{ 'is-active': mineOnly }" :aria-pressed="mineOnly" @click="toggleMineOnly">
            {{ t("capabilities.myCapabilities") }}
          </button>
        </template>
      </AdvancedFilterBar>

      <div class="pc-chips" role="group" :aria-label="t('capabilities.presetsLabel')">
        <span class="pc-toolbar__label">{{ t("capabilities.presetsLabel") }}</span>
        <button
          v-for="preset in PRESETS"
          :key="preset.key"
          type="button"
          class="pc-chip"
          :class="{ 'is-active': viewMode === preset.view && metric === preset.metric }"
          @click="applyPreset(preset.view, preset.metric)"
        >
          {{ t(`capabilities.${preset.key}`) }}
        </button>
      </div>

      <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>

      <!-- View 1: Nested Box Map -->
      <template v-if="viewMode === 'nested'">
        <div v-if="visibleRoots.length > 0" class="nested-grid">
          <section v-for="cap in visibleRoots" :key="cap.id" :class="['nested-box', heatmapClass(cap)]">
            <div class="nested-box__top">
              <div class="nested-box__title">
                <span class="nested-box__level">{{ cap.level_name }}</span>
                <RouterLink :to="`/inventory/${cap.id}`" class="nested-box__name">{{ cap.name }}</RouterLink>
              </div>
              <div class="nested-box__badges">
                <span class="pc-badge">{{ t("capabilities.appsCount", { count: cap.rolled_up_app_count }) }}</span>
                <button
                  v-if="cap.children.length > 0"
                  type="button"
                  class="pc-icon-btn"
                  :title="t('capabilities.drillDown')"
                  :aria-label="t('capabilities.drillDown')"
                  @click="drillDown(cap)"
                >
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M15 3h6v6M10 14 21 3M21 14v7H3V3h7" /></svg>
                </button>
              </div>
            </div>
            <p class="nested-box__breakdown">{{ formatBreakdown(cap.metric_breakdown) }}</p>
            <div v-if="cap.subscriptions?.length" class="nested-box__owners">
              <OnyxTag
                v-for="sub in cap.subscriptions"
                :key="sub.id"
                :label="`${sub.role}: ${sub.user_display_name || sub.user_email}`"
                :color="sub.role === 'Accountable' ? 'warning' : 'info'"
              />
            </div>

            <div v-if="cap.children.length > 0" class="nested-box__children">
              <button
                v-for="child in cap.children"
                :key="child.id"
                type="button"
                :class="['nested-subbox', heatmapClass(child)]"
                @click="drillDown(child)"
              >
                <span class="nested-subbox__head">
                  <strong>{{ child.name }}</strong>
                  <span class="pc-muted">{{ t("capabilities.appsCount", { count: child.rolled_up_app_count }) }}</span>
                </span>
                <small>{{ formatBreakdown(child.metric_breakdown) }}</small>
                <span v-if="child.children.length > 0" class="nested-subbox__leafs">
                  <span v-for="leaf in child.children" :key="leaf.id" class="cap-leaf">{{ leaf.name }} ({{ leaf.rolled_up_app_count }})</span>
                </span>
              </button>
            </div>

            <div v-if="cap.rolled_up_applications.length > 0" class="nested-box__apps">
              <RouterLink v-for="app in cap.rolled_up_applications" :key="app.id" :to="`/inventory/${app.id}`" class="pc-name-link">
                {{ app.name }}
              </RouterLink>
            </div>
          </section>
        </div>
        <div v-else class="pc-empty">
          <p class="pc-empty__title">{{ t("capabilities.empty") }}</p>
        </div>
      </template>

      <!-- View 2: Treemap Heatmap -->
      <template v-else-if="viewMode === 'treemap'">
        <div v-if="treemapTiles.length > 0" class="treemap">
          <button
            v-for="tile in treemapTiles"
            :key="tile.id"
            type="button"
            :class="['treemap__tile', heatmapClass(tile)]"
            :style="{ flexGrow: Math.max(1, tile.rolled_up_app_count), flexBasis: `${Math.max(16, tile.rolled_up_app_count * 12)}rem` }"
            @click="tile.children.length > 0 ? drillDown(tile) : router.push(`/inventory/${tile.id}`)"
          >
            <span class="treemap__head">
              <span class="nested-box__level">{{ tile.level_name }}</span>
              <strong>{{ tile.name }}</strong>
            </span>
            <span class="treemap__kpi">
              <span class="treemap__pct">{{ t("capabilities.cloudPct", { pct: tile.cloud_readiness_pct }) }}</span>
              <span>{{ t("capabilities.appsCount", { count: tile.rolled_up_app_count }) }}</span>
            </span>
            <span class="treemap__breakdown">{{ formatBreakdown(tile.metric_breakdown) }}</span>
            <span v-if="tile.rolled_up_applications.length > 0" class="treemap__apps">
              <span v-for="app in tile.rolled_up_applications" :key="app.id" class="cap-leaf">{{ app.name }}</span>
            </span>
          </button>
        </div>
        <div v-else class="pc-empty">
          <p class="pc-empty__title">{{ t("capabilities.empty") }}</p>
        </div>
      </template>

      <!-- View 3: Hierarchical List -->
      <template v-else-if="viewMode === 'list'">
        <OnyxTable v-if="flatRows.length > 0">
          <template #head>
            <tr>
              <th>{{ t("inventory.colName") }}</th>
              <th>{{ t("capabilities.colLevel") }}</th>
              <th>{{ t("capabilities.colApps") }}</th>
              <th>{{ t("capabilities.colBreakdown") }}</th>
              <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
            </tr>
          </template>
          <tr v-for="row in flatRows" :key="row.node.id">
            <td :style="{ paddingLeft: `${row.indent * 1.25 + 0.75}rem` }">
              <RouterLink :to="`/inventory/${row.node.id}`" class="pc-name-link">{{ row.node.name }}</RouterLink>
            </td>
            <td><OnyxTag :label="row.node.level_name" color="info" /></td>
            <td class="pc-mono">{{ row.node.rolled_up_app_count }}</td>
            <td class="pc-muted">{{ formatBreakdown(row.node.metric_breakdown) }}</td>
            <td class="pc-row-actions">
              <button
                v-if="row.node.children.length > 0"
                type="button"
                class="pc-icon-btn"
                :title="t('capabilities.drillDown')"
                :aria-label="t('capabilities.drillDown')"
                @click="drillDown(row.node)"
              >
                <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M15 3h6v6M10 14 21 3M21 14v7H3V3h7" /></svg>
              </button>
            </td>
          </tr>
        </OnyxTable>
        <div v-else class="pc-empty">
          <p class="pc-empty__title">{{ t("capabilities.empty") }}</p>
        </div>
      </template>

      <!-- View 4: Vue Flow Hierarchy Graph -->
      <div v-else class="cap-flow">
        <VueFlow :nodes="flowGraph.nodes" :edges="flowGraph.edges" fit-view-on-init @node-click="onFlowNodeClick">
          <Background />
          <Controls />
        </VueFlow>
      </div>
    </div>
  </OnyxPageLayout>
</template>

<style scoped lang="scss">
.cap-crumb {
  border: none;
  background: none;
  padding: 0;
  font: inherit;
  color: var(--accent-strong);
  cursor: pointer;

  &:hover:not(:disabled) {
    text-decoration: underline;
  }

  &:disabled {
    color: var(--foreground);
    cursor: default;
  }
}

.cap-leaf {
  display: inline-flex;
  padding: 0.1rem 0.45rem;
  border-radius: 6px;
  background: var(--surface);
  border: 1px solid var(--border-subtle);
  font-size: 0.72rem;
  color: var(--muted);
}

.nested-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(22rem, 1fr));
  gap: 1rem;
}

.nested-box {
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
  padding: 1rem 1.1rem;
  border: 1px solid var(--border);
  border-left-width: 4px;
  border-radius: var(--pc-radius-lg);

  &__top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 0.75rem;
  }

  &__title {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    min-width: 0;
  }

  &__level {
    font-size: 0.68rem;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--muted);
  }

  &__name {
    font-size: 1.05rem;
    font-weight: 600;
    color: var(--foreground);
    text-decoration: none;

    &:hover {
      color: var(--accent-strong);
    }
  }

  &__badges {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    flex-shrink: 0;
  }

  &__breakdown {
    margin: 0;
    font-size: 0.8rem;
    color: var(--muted);
  }

  &__owners {
    display: flex;
    flex-wrap: wrap;
    gap: 0.3rem;
  }

  &__children {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(12rem, 1fr));
    gap: 0.5rem;
  }

  &__apps {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem 0.9rem;
    padding-top: 0.6rem;
    border-top: 1px solid var(--border-subtle);
    font-size: 0.8rem;
  }
}

.nested-subbox {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;
  padding: 0.6rem 0.7rem;
  border: 1px solid var(--border);
  border-radius: var(--pc-radius);
  font: inherit;
  color: inherit;
  text-align: left;
  cursor: pointer;

  &:hover {
    border-color: var(--accent);
  }

  &__head {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.5rem;
    font-size: 0.85rem;
  }

  small {
    font-size: 0.75rem;
    color: var(--muted);
  }

  &__leafs {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }
}

.treemap {
  display: flex;
  flex-wrap: wrap;
  gap: 0.6rem;

  &__tile {
    min-height: 10rem;
    padding: 1rem;
    border: 1px solid var(--border);
    border-left-width: 4px;
    border-radius: var(--pc-radius-lg);
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: 0.5rem;
    font: inherit;
    color: inherit;
    text-align: left;
    cursor: pointer;

    &:hover {
      box-shadow: var(--focus-ring);
    }
  }

  &__head {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
  }

  &__kpi {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    font-size: 0.8rem;
    color: var(--muted);
  }

  &__pct {
    font-size: 1.35rem;
    font-weight: 600;
    color: var(--foreground);
    font-variant-numeric: tabular-nums;
  }

  &__breakdown {
    font-size: 0.78rem;
    color: var(--muted);
  }

  &__apps {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }
}

.heat--success {
  border-left-color: var(--accent);
  background: color-mix(in srgb, var(--accent-soft) 45%, var(--surface));
}

.heat--warning {
  border-left-color: var(--warn);
  background: color-mix(in srgb, var(--warn-soft) 45%, var(--surface));
}

.heat--danger {
  border-left-color: var(--neg);
  background: color-mix(in srgb, var(--neg-soft) 45%, var(--surface));
}

.heat--info {
  border-left-color: var(--info);
  background: color-mix(in srgb, var(--info-soft) 45%, var(--surface));
}

.heat--neutral {
  border-left-color: var(--border-strong);
  background: var(--surface);
}

.nested-subbox {
  border-left-width: 3px;
}

.cap-flow {
  height: 36rem;
  border: 1px solid var(--border);
  border-radius: var(--pc-radius-lg);
  background: var(--surface);
  overflow: hidden;
}
</style>
