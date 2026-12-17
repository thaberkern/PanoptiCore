<script setup lang="ts">
import { Background } from "@vue-flow/background";
import { Controls } from "@vue-flow/controls";
import { type Edge, type Node, VueFlow } from "@vue-flow/core";
import { MiniMap } from "@vue-flow/minimap";
import { OnyxButton, OnyxHeadline, OnyxPageLayout, OnyxTag } from "sit-onyx";
import { onMounted, ref, watch } from "vue";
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

const nodes = ref<Node[]>([]);
const edges = ref<Edge[]>([]);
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
    PanotpiCore ARM (${activeDto.value.scope}) · ${escapeXml(activeDto.value.root_name)} · Generated ${activeDto.value.generated_at} · ${escapeXml(window.location.href)}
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
    <div class="arm-page">
      <div class="arm-page__header">
        <OnyxHeadline is="h1">{{ t("arm.title") }}</OnyxHeadline>
        <OnyxTag
          :label="selectedPinnedId ? t('arm.pinnedDiagrams') : t('arm.liveMode')"
          :color="selectedPinnedId ? 'info' : 'success'"
        />
      </div>

      <div class="arm-page__toolbar">
        <label class="arm-page__field">
          <span>{{ t("arm.scopeLabel") }}</span>
          <select v-model="scope" class="arm-page__select">
            <option value="product">{{ t("arm.scopeProduct") }}</option>
            <option value="domain">{{ t("arm.scopeDomain") }}</option>
          </select>
        </label>

        <label class="arm-page__field">
          <span>{{ t("arm.rootLabel") }}</span>
          <select v-model="rootId" class="arm-page__select" @change="generateLive()">
            <option v-for="c in candidates" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select>
        </label>

        <label v-if="savedDiagrams.length > 0" class="arm-page__field">
          <span>{{ t("arm.pinnedDiagrams") }}</span>
          <select v-model="selectedPinnedId" class="arm-page__select" @change="handleSelectPinned">
            <option value="">{{ t("arm.liveMode") }}</option>
            <option v-for="d in savedDiagrams" :key="d.id" :value="d.id">
              {{ d.name }} (v{{ d.version }})
            </option>
          </select>
        </label>

        <div class="arm-page__toggles">
          <label><input v-model="showData" type="checkbox" @change="generateLive()" /> {{ t("arm.showData") }}</label>
          <label><input v-model="showCapabilities" type="checkbox" @change="generateLive()" /> {{ t("arm.showCapabilities") }}</label>
          <label><input v-model="showPlatforms" type="checkbox" @change="generateLive()" /> {{ t("arm.showPlatforms") }}</label>
        </div>

        <div class="arm-page__actions">
          <OnyxButton :label="t('arm.generateAction')" mode="outline" @click="generateLive()" />
          <OnyxButton :label="t('arm.pinAction')" @click="handlePinLayout" />
          <OnyxButton :label="t('arm.exportSvgAction')" mode="outline" @click="handleExportSvg" />
        </div>
      </div>

      <p class="arm-page__hint">{{ t("arm.hintClickNode") }}</p>
      <p v-if="statusMessage" class="arm-page__status">{{ statusMessage }}</p>
      <p v-if="newNodesCount > 0" class="arm-page__notice">
        {{ t("arm.newNodesNotice", { count: newNodesCount }) }}
      </p>
      <p v-if="errorMessage" class="arm-page__error">{{ errorMessage }}</p>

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
.arm-page {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-md);

  &__header {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-sm);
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

  &__toggles {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-sm);
    height: 2.5rem;
    font-size: 0.875rem;
  }

  &__actions {
    display: flex;
    gap: var(--onyx-spacing-xs);
  }

  &__hint {
    margin: 0;
    font-size: 0.875rem;
    color: var(--onyx-color-text-icons-neutral-medium);
  }

  &__status {
    margin: 0;
    color: var(--onyx-color-text-icons-success-intense);
  }

  &__notice {
    margin: 0;
    color: var(--onyx-color-text-icons-warning-intense);
  }

  &__error {
    margin: 0;
    color: var(--onyx-color-text-icons-danger-intense);
  }
}

.arm-canvas {
  height: 38rem;
  border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
  border-radius: var(--onyx-radius-md);
  background: var(--onyx-color-base-background-blank);
}
</style>
