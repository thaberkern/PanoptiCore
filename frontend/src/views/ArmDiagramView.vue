<script setup lang="ts">
import type { Edge, Node } from "@vue-flow/core";
import { onMounted, ref, shallowRef, useTemplateRef, watch } from "vue";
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
import type { Rect } from "@/arm/geometry";
import { type ArmEdgeData, type ArmNodeData, layoutArmDiagram } from "@/arm/layout";
import DiagramCanvas from "@/components/DiagramCanvas.vue";
import PageHeader from "@/components/PageHeader.vue";
import LandscapeBar from "@/components/roadmap/LandscapeBar.vue";
import { errorText } from "@/composables/useAction";
import { useLandscape } from "@/composables/useLandscape";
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
const bounds = shallowRef<Rect>({ x: 0, y: 0, width: 0, height: 0 });
const canvas = useTemplateRef("canvas");
const statusMessage = ref("");
const newNodesCount = ref(0);
const landscape = useLandscape(() => generateLive());
const { marks, isPlanned } = landscape;
const errorMessage = ref("");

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
    }, landscape.selection.value);
    activeDto.value = dto;
    const laidOut = await layoutArmDiagram(dto, pinnedPositions, (phase) => t(`lifecycle.${phase}`));
    nodes.value = laidOut.nodes;
    markNodes();
    edges.value = laidOut.edges;
    newNodesCount.value = laidOut.newEntityIds.length;
    bounds.value = laidOut.bounds;
  } catch (err) {
    nodes.value = [];
    edges.value = [];
    errorMessage.value = errorText(err);
  }
}

/** Outlines new and changed assets, also in the SVG export. */
function markNodes() {
  if (marks.value.size === 0) return;
  nodes.value = nodes.value.map((node) => {
    const mark = node.data && marks.value.get(node.data.entityId);
    if (!mark || !node.data) return node;
    const stroke = mark === "added" ? "var(--accent-strong)" : "var(--warn)";
    const { shape } = node.data;
    return {
      ...node,
      data: { ...node.data, shape: { ...shape, stroke } },
      style: { ...(node.style as Record<string, string>), border: `${shape.strokeWidth}px ${shape.dash ? "dashed" : "solid"} ${stroke}`, boxShadow: `0 0 0 2px ${stroke}` },
    };
  });
}
watch(marks, markNodes);

async function handlePinLayout() {
  if (!authStore.accessToken || !activeDto.value || !canvas.value) return;
  const positions = canvas.value.positions();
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
  if (!activeDto.value || !canvas.value || nodes.value.length === 0) return;
  const dto = activeDto.value;
  const boxes = new Map(canvas.value.boxes().map((box) => [box.id, box]));
  const routes = canvas.value.routes();

  const svg = buildArmSvg({
    nodes: nodes.value.flatMap((n) => {
      const box = boxes.get(n.id);
      return box && n.data ? [{ ...box, lines: n.data.lines, shape: n.data.shape, isContainer: n.data.isContainer }] : [];
    }),
    edges: edges.value.flatMap((e) => {
      const route = routes.get(e.id);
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
        <HButton v-if="authStore.canEdit && !isPlanned" :label="t('arm.pinAction')" @click="handlePinLayout" />
      </template>
    </PageHeader>

    <LandscapeBar :landscape="landscape" />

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

    <DiagramCanvas
      ref="canvas"
      :nodes="nodes"
      :edges="edges"
      :bounds="bounds"
      @open="(id) => router.push(`/inventory/${id}`)"
    />
  </div>
</template>
