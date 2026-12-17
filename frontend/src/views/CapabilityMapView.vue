<script setup lang="ts">
import { Background } from "@vue-flow/background";
import { Controls } from "@vue-flow/controls";
import { type Edge, type Node, VueFlow } from "@vue-flow/core";
import {
  OnyxButton,
  OnyxCard,
  OnyxEmpty,
  OnyxHeadline,
  OnyxInput,
  OnyxLink,
  OnyxPageLayout,
  OnyxTab,
  OnyxTable,
  OnyxTabs,
  OnyxTag,
} from "sit-onyx";
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";
import {
  apiClient,
  type AdvancedFilterDTO,
  type AttributeDefinitionDTO,
  type CapabilityAnalyticsNodeDTO,
  type ElementTypeDTO,
  type MetaType,
} from "@/api/client";
import AdvancedFilterBar from "@/components/AdvancedFilterBar.vue";
import { useAuthStore } from "@/stores/auth";

const { t } = useI18n();
const authStore = useAuthStore();
const router = useRouter();

const viewMode = ref("nested");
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
    errorMessage.value = err instanceof Error ? err.message : "Failed to load Capability Analytics";
  }
}

function toggleMineOnly() {
  mineOnly.value = !mineOnly.value;
  breadcrumb.value = [];
  void loadAnalytics();
}

function applyPreset(targetView: string, targetMetric: string) {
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

// Active tiles for Treemap (children of drilled-in root, or top-level roots)
const treemapTiles = computed<CapabilityAnalyticsNodeDTO[]>(() => {
  if (roots.value.length === 1 && roots.value[0].children.length > 0) {
    return roots.value[0].children;
  }
  return roots.value;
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
    <div class="cap-map">
      <div class="cap-map__header">
        <OnyxHeadline is="h1">{{ t("capabilities.title") }}</OnyxHeadline>
        <p class="cap-map__subtitle">{{ t("capabilities.subtitle") }}</p>
      </div>

      <!-- Breadcrumb Drilldown -->
      <div class="cap-map__breadcrumbs">
        <OnyxButton :label="t('capabilities.allLevels')" mode="plain" density="compact" @click="jumpBreadcrumb(-1)" />
        <template v-for="(crumb, idx) in breadcrumb" :key="crumb.id">
          <span>/</span>
          <OnyxButton :label="crumb.name" mode="plain" density="compact" @click="jumpBreadcrumb(idx)" />
        </template>
      </div>

      <!-- Shared Filter & Heatmap Controls -->
      <div class="cap-map__toolbar">
        <OnyxInput
          v-model="searchQuery"
          :label="t('capabilities.searchLabel')"
          type="search"
          :placeholder="t('capabilities.searchPlaceholder')"
        />

        <label class="cap-map__field">
          <span>{{ t("capabilities.heatmapMetric") }}</span>
          <select v-model="metric" class="cap-map__select" @change="loadAnalytics">
            <option value="hosting_model">Hosting Model (Cloud vs. OnPrem)</option>
            <option value="lifecycle">Lifecycle Phase</option>
            <option
              v-for="m in availableMetrics.filter((a) => a.key !== 'hosting_model')"
              :key="m.key"
              :value="m.key"
            >
              {{ m.label }}
            </option>
          </select>
        </label>

        <OnyxButton
          :label="mineOnly ? t('capabilities.showingMine') : t('capabilities.myCapabilities')"
          :mode="mineOnly ? 'default' : 'outline'"
          @click="toggleMineOnly"
        />
      </div>

      <!-- Owner-Cockpit Dynamic Question Presets -->
      <div class="cap-map__presets">
        <span class="cap-map__presets-label">{{ t("capabilities.presetsLabel") }}:</span>
        <OnyxButton
          :label="t('capabilities.presetCloud')"
          mode="outline"
          density="compact"
          @click="applyPreset('treemap', 'hosting_model')"
        />
        <OnyxButton
          :label="t('capabilities.presetEol')"
          mode="outline"
          density="compact"
          @click="applyPreset('treemap', 'lifecycle')"
        />
        <OnyxButton
          :label="t('capabilities.presetSourcing')"
          mode="outline"
          density="compact"
          @click="applyPreset('nested', 'sourcing')"
        />
        <OnyxButton
          :label="t('capabilities.presetCriticality')"
          mode="outline"
          density="compact"
          @click="applyPreset('treemap', 'business_criticality')"
        />
      </div>

      <AdvancedFilterBar
        v-model="advancedFilter"
        scope="capabilities"
        :meta-types="metaTypes"
        :element-types="elementTypes"
        :attribute-defs="allAttributeDefs"
        @apply="loadAnalytics"
      />

      <p v-if="errorMessage" class="cap-map__error">{{ errorMessage }}</p>

      <OnyxTabs v-model="viewMode" :label="t('capabilities.title')">
        <!-- View 1: Nested Box Map -->
        <OnyxTab value="nested" :label="t('capabilities.viewNested')">
          <div v-if="roots.length > 0" class="nested-grid">
            <OnyxCard
              v-for="cap in roots"
              :key="cap.id"
              :class="['nested-box', heatmapClass(cap)]"
            >
              <div class="nested-box__top">
                <div>
                  <OnyxTag :label="cap.level_name" color="neutral" density="compact" />
                  <OnyxLink :href="`/inventory/${cap.id}`">
                    <OnyxHeadline is="h2">{{ cap.name }}</OnyxHeadline>
                  </OnyxLink>
                </div>
                <div class="nested-box__badges">
                  <OnyxTag :label="t('capabilities.appsCount', { count: cap.rolled_up_app_count })" color="info" />
                  <OnyxButton
                    v-if="cap.children.length > 0"
                    :label="t('capabilities.drillDown')"
                    mode="outline"
                    density="compact"
                    @click="drillDown(cap)"
                  />
                </div>
              </div>
              <p class="nested-box__breakdown">{{ formatBreakdown(cap.metric_breakdown) }}</p>
              <div v-if="cap.subscriptions?.length" class="nested-box__owners">
                <OnyxTag
                  v-for="sub in cap.subscriptions"
                  :key="sub.id"
                  :label="`${sub.role}: ${sub.user_display_name || sub.user_email}`"
                  :color="sub.role === 'Accountable' ? 'warning' : 'info'"
                  density="compact"
                />
              </div>

              <div v-if="cap.children.length > 0" class="nested-box__children">
                <div
                  v-for="child in cap.children"
                  :key="child.id"
                  :class="['nested-subbox', heatmapClass(child)]"
                  @click="drillDown(child)"
                >
                  <div class="nested-subbox__head">
                    <strong>{{ child.name }}</strong>
                    <OnyxTag :label="`${child.rolled_up_app_count} App(s)`" color="neutral" density="compact" />
                  </div>
                  <small>{{ formatBreakdown(child.metric_breakdown) }}</small>
                  <div v-if="child.children.length > 0" class="nested-subbox__leafs">
                    <OnyxTag
                      v-for="leaf in child.children"
                      :key="leaf.id"
                      :label="`${leaf.name} (${leaf.rolled_up_app_count})`"
                      color="neutral"
                      density="compact"
                    />
                  </div>
                </div>
              </div>

              <div v-if="cap.rolled_up_applications.length > 0" class="nested-box__apps">
                <OnyxLink
                  v-for="app in cap.rolled_up_applications"
                  :key="app.id"
                  :href="`/inventory/${app.id}`"
                >
                  {{ app.name }}
                </OnyxLink>
              </div>
            </OnyxCard>
          </div>
          <OnyxEmpty v-else>{{ t("capabilities.empty") }}</OnyxEmpty>
        </OnyxTab>

        <!-- View 2: Treemap / TreeChart Heatmap -->
        <OnyxTab value="treemap" :label="t('capabilities.viewTreemap')">
          <div v-if="treemapTiles.length > 0" class="treemap">
            <div
              v-for="tile in treemapTiles"
              :key="tile.id"
              :class="['treemap__tile', heatmapClass(tile)]"
              :style="{ flexGrow: Math.max(1, tile.rolled_up_app_count), flexBasis: `${Math.max(18, tile.rolled_up_app_count * 14)}rem` }"
              @click="tile.children.length > 0 ? drillDown(tile) : router.push(`/inventory/${tile.id}`)"
            >
              <div class="treemap__head">
                <OnyxTag :label="tile.level_name" color="neutral" density="compact" />
                <strong>{{ tile.name }}</strong>
              </div>
              <div class="treemap__kpi">
                <span class="treemap__pct">{{ tile.cloud_readiness_pct }}% Cloud</span>
                <span>{{ tile.rolled_up_app_count }} App(s)</span>
              </div>
              <div class="treemap__breakdown">{{ formatBreakdown(tile.metric_breakdown) }}</div>
              <div v-if="tile.rolled_up_applications.length > 0" class="treemap__apps">
                <span v-for="app in tile.rolled_up_applications" :key="app.id" class="treemap__app-chip">
                  {{ app.name }}
                </span>
              </div>
            </div>
          </div>
          <OnyxEmpty v-else>{{ t("capabilities.empty") }}</OnyxEmpty>
        </OnyxTab>

        <!-- View 3: Hierarchical List -->
        <OnyxTab value="list" :label="t('capabilities.viewList')">
          <OnyxTable striped>
            <template #head>
              <tr>
                <th>{{ t("inventory.colName") }}</th>
                <th>{{ t("capabilities.colLevel") }}</th>
                <th>{{ t("capabilities.colApps") }}</th>
                <th>{{ t("capabilities.colBreakdown") }}</th>
                <th>{{ t("admin.colActions") }}</th>
              </tr>
            </template>
            <tr v-for="row in flatRows" :key="row.node.id">
              <td :style="{ paddingLeft: `${row.indent * 1.5 + 0.75}rem` }">
                <OnyxLink :href="`/inventory/${row.node.id}`">
                  <strong>{{ row.node.name }}</strong>
                </OnyxLink>
              </td>
              <td><OnyxTag :label="row.node.level_name" color="info" density="compact" /></td>
              <td>{{ row.node.rolled_up_app_count }}</td>
              <td>{{ formatBreakdown(row.node.metric_breakdown) }}</td>
              <td>
                <OnyxButton
                  v-if="row.node.children.length > 0"
                  :label="t('capabilities.drillDown')"
                  mode="outline"
                  density="compact"
                  @click="drillDown(row.node)"
                />
              </td>
            </tr>
          </OnyxTable>
        </OnyxTab>

        <!-- View 4: Vue Flow Hierarchy Graph -->
        <OnyxTab value="graph" :label="t('capabilities.viewGraph')">
          <div class="cap-flow">
            <VueFlow
              :nodes="flowGraph.nodes"
              :edges="flowGraph.edges"
              fit-view-on-init
              @node-click="onFlowNodeClick"
            >
              <Background />
              <Controls />
            </VueFlow>
          </div>
        </OnyxTab>
      </OnyxTabs>
    </div>
  </OnyxPageLayout>
</template>

<style scoped lang="scss">
.cap-map {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-md);

  &__subtitle {
    margin-top: var(--onyx-spacing-2xs);
    color: var(--onyx-color-text-icons-neutral-medium);
  }

  &__breadcrumbs {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--onyx-spacing-2xs);
  }

  &__toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--onyx-spacing-md);
  }

  &__field {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-3xs);
    font-size: 0.875rem;
  }

  &__select {
    height: 2.5rem;
    padding: 0 var(--onyx-spacing-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
    background: var(--onyx-color-base-background-blank);
    color: var(--onyx-color-text-icons-neutral-intense);
  }

  &__error {
    color: var(--onyx-color-text-icons-danger-intense);
  }

  &__presets {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--onyx-spacing-xs);
  }

  &__presets-label {
    font-size: 0.85rem;
    color: var(--onyx-color-text-icons-neutral-medium);
  }
}

.nested-box__owners {
  display: flex;
  flex-wrap: wrap;
  gap: var(--onyx-spacing-3xs);
  margin-bottom: var(--onyx-spacing-xs);
}

.nested-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(24rem, 1fr));
  gap: var(--onyx-spacing-md);
}

.nested-box {
  border-left: 4px solid var(--onyx-color-component-border-neutral);

  &__top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: var(--onyx-spacing-sm);
  }

  &__badges {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-2xs);
  }

  &__breakdown {
    font-size: 0.85rem;
    color: var(--onyx-color-text-icons-neutral-medium);
    margin: var(--onyx-spacing-xs) 0;
  }

  &__children {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
    gap: var(--onyx-spacing-sm);
    margin-top: var(--onyx-spacing-sm);
  }

  &__apps {
    display: flex;
    flex-wrap: wrap;
    gap: var(--onyx-spacing-sm);
    margin-top: var(--onyx-spacing-sm);
    padding-top: var(--onyx-spacing-xs);
    border-top: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    font-size: 0.85rem;
  }
}

.nested-subbox {
  padding: var(--onyx-spacing-sm);
  border-radius: var(--onyx-radius-sm);
  border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
  cursor: pointer;

  &__head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: var(--onyx-spacing-xs);
  }

  &__leafs {
    display: flex;
    flex-wrap: wrap;
    gap: var(--onyx-spacing-3xs);
    margin-top: var(--onyx-spacing-xs);
  }
}

.treemap {
  display: flex;
  flex-wrap: wrap;
  gap: var(--onyx-spacing-sm);

  &__tile {
    min-height: 11rem;
    padding: var(--onyx-spacing-md);
    border-radius: var(--onyx-radius-md);
    border: 2px solid var(--onyx-color-component-border-neutral);
    cursor: pointer;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    gap: var(--onyx-spacing-xs);
  }

  &__head {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-xs);
  }

  &__kpi {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
  }

  &__pct {
    font-size: 1.35rem;
    font-weight: 700;
  }

  &__breakdown {
    font-size: 0.85rem;
  }

  &__apps {
    display: flex;
    flex-wrap: wrap;
    gap: var(--onyx-spacing-3xs);
  }

  &__app-chip {
    font-size: 0.75rem;
    padding: 2px 6px;
    border-radius: var(--onyx-radius-sm);
    background: var(--onyx-color-base-background-blank);
  }
}

.heat--success {
  border-color: var(--onyx-color-base-success-500);
  background: color-mix(in srgb, var(--onyx-color-base-success-100) 55%, var(--onyx-color-base-background-blank));
}

.heat--warning {
  border-color: var(--onyx-color-base-warning-500);
  background: color-mix(in srgb, var(--onyx-color-base-warning-100) 55%, var(--onyx-color-base-background-blank));
}

.heat--danger {
  border-color: var(--onyx-color-base-danger-500);
  background: color-mix(in srgb, var(--onyx-color-base-danger-100) 55%, var(--onyx-color-base-background-blank));
}

.heat--info {
  border-color: var(--onyx-color-base-info-500);
  background: color-mix(in srgb, var(--onyx-color-base-info-100) 55%, var(--onyx-color-base-background-blank));
}

.heat--neutral {
  border-color: var(--onyx-color-component-border-neutral);
  background: var(--onyx-color-base-background-tinted);
}

.cap-flow {
  height: 36rem;
  border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
  border-radius: var(--onyx-radius-md);
  background: var(--onyx-color-base-background-blank);
}
</style>
