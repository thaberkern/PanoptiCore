<script setup lang="ts">
import { Background } from "@vue-flow/background";
import { Controls } from "@vue-flow/controls";
import { type Edge, type Node, VueFlow } from "@vue-flow/core";
import { MiniMap } from "@vue-flow/minimap";
import { OnyxButton, OnyxPageLayout, OnyxTag } from "sit-onyx";
import { onMounted, ref, shallowRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";
import {
  apiClient,
  type AutoDiagramDTO,
  type ComponentDTO,
  type NodePositionDTO,
  type PinnedDiagramDTO,
} from "@/api/client";
import { layoutArmDiagram } from "@/arm/layout";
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
const nodes = shallowRef<Node[]>([]);
const edges = shallowRef<Edge[]>([]);
const statusMessage = ref("");
const newNodesCount = ref(0);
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
    });
    activeDto.value = dto;
    const laidOut = await layoutArmDiagram(dto, pinnedPositions);
    nodes.value = laidOut.nodes;
    edges.value = laidOut.edges;
    newNodesCount.value = laidOut.newEntityIds.length;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to generate ARM diagram";
  }
}

async function handlePinLayout() {
  if (!authStore.accessToken || !activeDto.value) return;
  const positions: Record<string, NodePositionDTO> = {};
  for (const n of nodes.value) {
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
  if (!activeDto.value) return;
  const padding = 40;
  const maxX = Math.max(800, ...nodes.value.map((n) => n.position.x + 260));
  const maxY = Math.max(500, ...nodes.value.map((n) => n.position.y + 120));

  const rects = nodes.value
    .map(
      (n) =>
        `<g transform="translate(${n.position.x + padding},${n.position.y + padding})">` +
        `<rect width="220" height="68" rx="8" fill="#ffffff" stroke="#0f766e" stroke-width="2" />` +
        `<text x="12" y="28" font-family="sans-serif" font-size="13" font-weight="600" fill="#0f172a">${escapeXml(String(n.data?.label ?? n.id).split("\n")[0])}</text>` +
        `<text x="12" y="48" font-family="sans-serif" font-size="11" fill="#475569">${escapeXml(String(n.data?.entityType ?? ""))} · ${escapeXml(String(n.data?.lifecyclePhase ?? ""))}</text>` +
        `</g>`,
    )
    .join("");

  const svg = `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="${maxX + padding}" height="${maxY + padding + 32}" viewBox="0 0 ${maxX + padding} ${maxY + padding + 32}">
  <rect width="100%" height="100%" fill="#f8fafc" />
  ${rects}
  <text x="16" y="${maxY + padding + 18}" font-family="sans-serif" font-size="11" fill="#64748b">
    PanoptiCore ARM (${activeDto.value.scope}) · ${escapeXml(activeDto.value.root_name)} · Generated ${activeDto.value.generated_at} · ${escapeXml(window.location.href)}
  </text>
</svg>`;

  const blob = new Blob([svg], { type: "image/svg+xml;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `arm-${activeDto.value.scope}-${activeDto.value.root_name.toLowerCase().replace(/\s+/g, "-")}.svg`;
  a.click();
  URL.revokeObjectURL(url);
}

function escapeXml(str: string): string {
  return str.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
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
  <OnyxPageLayout>
    <div class="pc-page">
      <PageHeader :title="t('arm.title')" :subtitle="t('arm.hintClickNode')">
        <template #title-extra>
          <OnyxTag
            :label="selectedPinnedId ? t('arm.pinnedMode') : t('arm.liveMode')"
            :color="selectedPinnedId ? 'info' : 'success'"
          />
        </template>
        <template #actions>
          <OnyxButton :label="t('arm.exportSvgAction')" mode="outline" @click="handleExportSvg" />
          <OnyxButton :label="t('arm.pinAction')" @click="handlePinLayout" />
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
        <VueFlow :nodes="nodes" :edges="edges" fit-view-on-init @node-click="onNodeClick">
          <Background />
          <Controls />
          <MiniMap />
        </VueFlow>
      </div>
    </div>
  </OnyxPageLayout>
</template>

<style scoped lang="scss">
.arm-canvas {
  height: max(32rem, calc(100vh - 16rem));
  border: 1px solid var(--border);
  border-radius: var(--pc-radius-lg);
  background: var(--surface);
  overflow: hidden;
}
</style>
