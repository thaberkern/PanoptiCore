<script setup lang="ts">
import { Background } from "@vue-flow/background";
import { ControlButton, Controls } from "@vue-flow/controls";
import { BaseEdge, type Edge, type Node, useVueFlow, VueFlow } from "@vue-flow/core";
import { MiniMap } from "@vue-flow/minimap";
import { computed, watch } from "vue";
import { useI18n } from "vue-i18n";
import type { NodePositionDTO } from "@/api/client";
import { type EdgeRoute, type NodeBox, type Rect, routeEdges } from "@/arm/geometry";
import type { ArmEdgeData, ArmNodeData } from "@/arm/layout";

/** Interactive canvas for diagrams with computed positions (ARM diagrams, capability graph, organization chart). */
const props = defineProps<{
  nodes: Node<ArmNodeData>[];
  edges: Edge<ArmEdgeData>[];
  /** Area to bring into view whenever a new layout arrives. */
  bounds: Rect;
}>();

const emit = defineEmits<{ open: [entityId: string] }>();

/** Content of nodes with the type `custom`. */
defineSlots<{ node?(props: { id: string; data: ArmNodeData }): unknown }>();

const { t } = useI18n();

// The store holds the live positions, also while and after nodes are dragged.
const { nodes: liveNodes, dimensions, viewport, setViewport, zoomIn, zoomOut } = useVueFlow();

const nodeBoxes = computed<NodeBox[]>(() =>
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
    props.edges.map((e) => ({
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

/** Everything on the canvas, including nodes the user has moved. */
function showAll() {
  const boxes = nodeBoxes.value;
  if (boxes.length === 0) return;
  const x = Math.min(...boxes.map((b) => b.x));
  const y = Math.min(...boxes.map((b) => b.y));
  showArea({
    x,
    y,
    width: Math.max(...boxes.map((b) => b.x + b.width)) - x,
    height: Math.max(...boxes.map((b) => b.y + b.height)) - y,
  });
}

const isMeasured = computed(() => dimensions.value.width > 0 && dimensions.value.height > 0);
watch([() => props.bounds, isMeasured], () => showArea(props.bounds), { flush: "post", immediate: true });

function onNodeClick(event: { node: Node }) {
  const entityId = event.node.data?.entityId;
  if (typeof entityId === "string" && entityId) emit("open", entityId);
}

defineExpose({
  boxes: (): NodeBox[] => nodeBoxes.value,
  routes: (): Map<string, EdgeRoute> => edgeRoutes.value,
  positions: (): Record<string, NodePositionDTO> =>
    Object.fromEntries(
      liveNodes.value.map((n) => [
        String(n.data?.entityId ?? n.id),
        { x: Math.round(n.position.x), y: Math.round(n.position.y) },
      ]),
    ),
});
</script>

<template>
  <div class="diagram-canvas">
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
      <template v-if="$slots.node" #node-custom="{ id, data }">
        <slot name="node" :id="id" :data="data" />
      </template>
      <Background />
      <Controls :show-zoom="false" :show-fit-view="false" :show-interactive="false">
        <ControlButton :title="t('diagram.zoomIn')" :aria-label="t('diagram.zoomIn')" @click="zoomIn()">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
        </ControlButton>
        <ControlButton :title="t('diagram.zoomOut')" :aria-label="t('diagram.zoomOut')" @click="zoomOut()">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12h14" /></svg>
        </ControlButton>
        <ControlButton :title="t('diagram.showAll')" :aria-label="t('diagram.showAll')" @click="showAll">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" /></svg>
        </ControlButton>
      </Controls>
      <MiniMap v-if="showMiniMap" pannable zoomable />
    </VueFlow>
  </div>
</template>

<style scoped lang="scss">
.diagram-canvas {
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

  :deep(.vue-flow__controls-button) {
    box-sizing: border-box;
    width: 28px;
    height: 28px;
    padding: 6px;

    svg {
      width: 100%;
      max-width: none;
      height: 100%;
      max-height: none;
      fill: none;
      stroke: currentColor;
      stroke-width: 2;
      stroke-linecap: round;
      stroke-linejoin: round;
    }
  }
}
</style>
