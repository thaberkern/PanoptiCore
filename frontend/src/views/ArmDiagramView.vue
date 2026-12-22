<script setup lang="ts">
import { Background } from "@vue-flow/background";
import { Controls } from "@vue-flow/controls";
import { BaseEdge, type Edge, type Node, useVueFlow, VueFlow } from "@vue-flow/core";
import { MiniMap } from "@vue-flow/minimap";
import { computed, onMounted, ref, shallowRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";
import { HButton, HTag } from "@/components/ui";
import {
  apiClient,
  type AutoDiagramDTO,
  type ComponentDTO,
  type NodePositionDTO,
  type PinnedDiagramDTO,
} from "@/api/client";
import { buildArmSvg, resolveCssColor } from "@/arm/exportSvg";
import { type Rect, routeEdges } from "@/arm/geometry";
import { type ArmEdgeData, type ArmNodeData, layoutArmDiagram } from "@/arm/layout";
import PageHeader from "@/components/PageHeader.vue";
import { useAuthStore } from "@/stores/auth";

const { t } = useI18n();
const authStore = useAuthStore();
const router = useRouter();

const scope = ref<"product" | "domain">("product");
const rootId = ref("");
const showData = ref(true);
const showCapabilities = ref(true);
const showPlatforms = ref(true);

const candidates = ref<ComponentDTO[]>([]);
const savedDiagrams = ref<PinnedDiagramDTO[]>([]);
const selectedPinnedId = ref("");
const activeDto = ref<AutoDiagramDTO | null>(null);

// shallowRef: Vue Flow node/edge types are too deep for ref() unwrapping (TS2589) and are replaced wholesale.
const nodes = shallowRef<Node<ArmNodeData>[]>([]);
const edges = shallowRef<Edge<ArmEdgeData>[]>([]);
const statusMessage = ref("");
const newNodesCount = ref(0);
const errorMessage = ref("");

// The store holds the live positions, also while and after nodes are dragged.
const { nodes: liveNodes, dimensions, viewport, setViewport } = useVueFlow();

const nodeBoxes = computed(() =>
  liveNodes.value.map((n) => ({
    id: n.id,
    parentId: n.parentNode,
    x: n.computedPosition.x,
    y: n.computedPosition.y,
    width: n.dimensions.width,
    height: n.dimensions.height,
  })),
);

const edgeRoutes = computed(() =>
  routeEdges(
    nodeBoxes.value,
    edges.value.map((e) => ({
      id: e.id,
      source: e.source,
      target: e.target,
      labelWidth: e.data?.labelWidth ?? 0,
      planned: e.data?.planned,
    })),
  ),
);

/** The minimap would only cover nodes while the whole diagram is in view. */
const showMiniMap = computed(() => {
  const { x, y, zoom } = viewport.value;
  return nodeBoxes.value.some(
    (box) =>
      box.x * zoom + x < 0 ||
      box.y * zoom + y < 0 ||
      (box.x + box.width) * zoom + x > dimensions.value.width ||
      (box.y + box.height) * zoom + y > dimensions.value.height,
  );
});

const MIN_ZOOM = 0.2;

/** Centers the area with a margin; independent of when Vue Flow has measured the nodes. */
function showArea(area: Rect) {
  const { width, height } = dimensions.value;
  if (!width || !height || !area.width || !area.height) return;
  const margin = 24;
  const fitting = Math.min((width - 2 * margin) / area.width, (height - 2 * margin) / area.height);
  const zoom = Math.max(MIN_ZOOM, Math.min(1.25, fitting));
  void setViewport({
    x: width / 2 - (area.x + area.width / 2) * zoom,
    y: height / 2 - (area.y + area.height / 2) * zoom,
    zoom,
  });
}

async function loadCandidates() {
  if (!authStore.accessToken) return;
  const targetType = scope.value === "product" ? "Application" : "Domain";
  try {
    const [page, diagList] = await Promise.all([
      apiClient.listComponents(authStore.accessToken, { type: targetType, limit: 100 }),
      apiClient.listDiagrams(authStore.accessToken),
    ]);
    candidates.value = page.items;
    savedDiagrams.value = diagList.items;

    if (!candidates.value.some((c) => c.id === rootId.value)) {
      rootId.value = candidates.value[0]?.id ?? "";
    }
    if (rootId.value) {
      await generateLive();
    } else {
      nodes.value = [];
      edges.value = [];
    }
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to load entities";
  }
}

async function generateLive(pinnedPositions?: Record<string, NodePositionDTO>) {
  if (!authStore.accessToken || !rootId.value) return;
  errorMessage.value = "";
  statusMessage.value = "";
  newNodesCount.value = 0;

  try {
    const dto = await apiClient.generateArmDiagram(authStore.accessToken, {
      scope: scope.value,
      root_id: rootId.value,
      show_data: showData.value,
      show_capabilities: showCapabilities.value,
      show_platforms: showPlatforms.value,
    });
    activeDto.value = dto;
    const laidOut = await layoutArmDiagram(dto, pinnedPositions);
    nodes.value = laidOut.nodes;
    edges.value = laidOut.edges;
    newNodesCount.value = laidOut.newEntityIds.length;
    showArea(laidOut.bounds);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to generate ARM diagram";
  }
}

async function handlePinLayout() {
  if (!authStore.accessToken || !activeDto.value) return;
  const positions: Record<string, NodePositionDTO> = {};
  for (const n of liveNodes.value) {
    const entityId = String(n.data?.entityId ?? n.id);
    positions[entityId] = { x: Math.round(n.position.x), y: Math.round(n.position.y) };
  }
  try {
    const saved = await apiClient.saveDiagram(authStore.accessToken, {
      id: selectedPinnedId.value || undefined,
      name: `${activeDto.value.root_name} (${activeDto.value.scope.toUpperCase()} ARM)`,
      scope: activeDto.value.scope,
      root_id: activeDto.value.root_id,
      filters: {
        show_data: showData.value,
        show_capabilities: showCapabilities.value,
        show_platforms: showPlatforms.value,
      },
      positions,
    });
    selectedPinnedId.value = saved.id;
    statusMessage.value = t("arm.pinnedSaved", { version: saved.version });
    const diagList = await apiClient.listDiagrams(authStore.accessToken);
    savedDiagrams.value = diagList.items;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to save diagram";
  }
}

async function handleSelectPinned() {
  if (!selectedPinnedId.value) {
    await generateLive();
    return;
  }
  const found = savedDiagrams.value.find((d) => d.id === selectedPinnedId.value);
  if (!found) return;
  scope.value = found.scope;
  rootId.value = found.root_id;
  await generateLive(found.positions);
}

function handleExportSvg() {
  if (!activeDto.value || nodes.value.length === 0) return;
  const dto = activeDto.value;
  const boxes = new Map(nodeBoxes.value.map((box) => [box.id, box]));

  const svg = buildArmSvg({
    nodes: nodes.value.flatMap((n) => {
      const box = boxes.get(n.id);
      return box && n.data ? [{ ...box, lines: n.data.lines, shape: n.data.shape, isContainer: n.data.isContainer }] : [];
    }),
    edges: edges.value.flatMap((e) => {
      const route = edgeRoutes.value.get(e.id);
      return route && e.data ? [{ ...e.data, route, label: String(e.label ?? "") }] : [];
    }),
    footer: [
      `PanoptiCore ARM (${dto.scope}) · ${dto.root_name} · Generated ${dto.generated_at}`,
      window.location.href,
    ],
    resolveColor: resolveCssColor,
  });

  const blob = new Blob([svg], { type: "image/svg+xml;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `arm-${activeDto.value.scope}-${activeDto.value.root_name.toLowerCase().replace(/\s+/g, "-")}.svg`;
  a.click();
  URL.revokeObjectURL(url);
}

function onNodeClick(event: { node: Node }) {
  const entityId = event.node.data?.entityId;
  if (typeof entityId === "string" && entityId) {
    void router.push(`/inventory/${entityId}`);
  }
}

watch(scope, () => {
  selectedPinnedId.value = "";
  void loadCandidates();
});

onMounted(loadCandidates);
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="t('arm.title')">
      <template #title-extra>
        <HTag
          :label="selectedPinnedId ? t('arm.pinnedMode') : t('arm.liveMode')"
          :color="selectedPinnedId ? 'info' : 'success'"
        />
      </template>
      <template #actions>
        <HButton :label="t('arm.exportSvgAction')" variant="secondary" @click="handleExportSvg" />
        <HButton :label="t('arm.pinAction')" @click="handlePinLayout" />
      </template>
    </PageHeader>

    <div class="pc-toolbar">
      <div class="pc-seg" role="group" :aria-label="t('arm.scopeLabel')">
        <button type="button" class="pc-seg__btn" :aria-pressed="scope === 'product'" @click="scope = 'product'">
          {{ t("arm.scopeProduct") }}
        </button>
        <button type="button" class="pc-seg__btn" :aria-pressed="scope === 'domain'" @click="scope = 'domain'">
          {{ t("arm.scopeDomain") }}
        </button>
      </div>

      <select v-model="rootId" :aria-label="t('arm.rootLabel')" :title="t('arm.rootLabel')" @change="generateLive()">
        <option v-for="c in candidates" :key="c.id" :value="c.id">{{ c.name }}</option>
      </select>

      <select
        v-if="savedDiagrams.length > 0"
        v-model="selectedPinnedId"
        :aria-label="t('arm.pinnedDiagrams')"
        :title="t('arm.pinnedDiagrams')"
        @change="handleSelectPinned"
      >
        <option value="">{{ t("arm.liveMode") }}</option>
        <option v-for="d in savedDiagrams" :key="d.id" :value="d.id">{{ d.name }} (v{{ d.version }})</option>
      </select>

      <span class="pc-toolbar__spacer" />

      <span class="pc-toolbar__label">{{ t("arm.layers") }}</span>
      <label class="pc-chip" :class="{ 'is-active': showData }">
        <input v-model="showData" type="checkbox" class="pc-sr-only" @change="generateLive()" />
        {{ t("arm.showData") }}
      </label>
      <label class="pc-chip" :class="{ 'is-active': showCapabilities }">
        <input v-model="showCapabilities" type="checkbox" class="pc-sr-only" @change="generateLive()" />
        {{ t("arm.showCapabilities") }}
      </label>
      <label class="pc-chip" :class="{ 'is-active': showPlatforms }">
        <input v-model="showPlatforms" type="checkbox" class="pc-sr-only" @change="generateLive()" />
        {{ t("arm.showPlatforms") }}
      </label>

      <button
        type="button"
        class="pc-icon-btn"
        :title="t('arm.generateAction')"
        :aria-label="t('arm.generateAction')"
        @click="generateLive()"
      >
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.64-6.36L21 8" /><path d="M21 3v5h-5" /></svg>
      </button>
    </div>

    <p v-if="statusMessage" class="pc-alert pc-alert--ok" role="status">{{ statusMessage }}</p>
    <p v-if="newNodesCount > 0" class="pc-alert pc-alert--warn">{{ t("arm.newNodesNotice", { count: newNodesCount }) }}</p>
    <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>

    <div class="arm-canvas">
      <VueFlow :nodes="nodes" :edges="edges" :nodes-connectable="false" :min-zoom="MIN_ZOOM" @node-click="onNodeClick">
        <template #edge-arm="{ id, label, data }">
          <BaseEdge
            v-if="edgeRoutes.get(id)"
            :id="id"
            :path="edgeRoutes.get(id)!.path"
            :label="label"
            :label-x="edgeRoutes.get(id)!.label.x"
            :label-y="edgeRoutes.get(id)!.label.y"
            label-show-bg
            :label-bg-padding="[6, 3]"
            :label-bg-border-radius="4"
            :style="{ stroke: data.stroke, strokeWidth: data.strokeWidth, strokeDasharray: data.dash }"
          />
        </template>
        <Background />
        <Controls />
        <MiniMap v-if="showMiniMap" pannable zoomable />
      </VueFlow>
    </div>
  </div>
</template>

<style scoped lang="scss">
.arm-canvas {
  height: max(32rem, calc(100vh - 16rem));
  border: 1px solid var(--border);
  border-radius: var(--pc-radius-lg);
  background: var(--surface);
  overflow: hidden;

  /* Edges end at the node border, the default connection dots have no function here. */
  :deep(.vue-flow__handle) {
    opacity: 0;
    pointer-events: none;
  }
}
</style>
