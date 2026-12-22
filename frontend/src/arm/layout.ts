import type { Edge, Node } from "@vue-flow/core";
import ELK, { type ElkNode } from "elkjs/lib/elk.bundled.js";
import type { AutoDiagramDTO, DiagramNodeDTO, NodePositionDTO } from "@/api/client";
import { LABEL_HEIGHT, type PlannedRoute, type Point, type Rect } from "@/arm/geometry";
import { EDGE_FONT_SIZE, measureText, NODE_FONT_SIZE, NODE_LINE_HEIGHT, wrapText } from "@/arm/text";

const elk = new ELK();

/** Never collides with a node id from the API (UUIDs). */
const ROOT_ID = "__root__";
const DEFAULT_WIDTH = 220;
const PADDING_X = 14;
const PADDING_Y = 12;
const MAX_LABEL_WIDTH = DEFAULT_WIDTH - 2 * PADDING_X - 4;

export interface ShapeStyle {
  fill: string;
  stroke: string;
  strokeWidth: number;
  dash?: string;
}

export interface ArmNodeData {
  label: string;
  lines: string[];
  shape: ShapeStyle;
  isContainer: boolean;
  entityId: string;
  entityType: string;
  role: string;
  lifecyclePhase: string;
}

export interface ArmEdgeData {
  labelWidth: number;
  planned?: PlannedRoute;
  stroke: string;
  strokeWidth: number;
  dash?: string;
}

/** A diagram node; `subtitle` replaces the default `Type · Sourcing · Phase` line. */
export type LayoutNode = DiagramNodeDTO & { subtitle?: string };

export type DiagramInput = Pick<AutoDiagramDTO, "scope" | "edges"> & { nodes: LayoutNode[] };

export interface LayoutResult {
  nodes: Node<ArmNodeData>[];
  edges: Edge<ArmEdgeData>[];
  newEntityIds: string[];
  /** Area covered by all nodes, including pinned positions. */
  bounds: Rect;
}

function shapeForRole(role: string): ShapeStyle {
  switch (role) {
    case "root":
      return { fill: "var(--accent-soft)", stroke: "var(--accent-strong)", strokeWidth: 2 };
    case "service":
      return { fill: "var(--info-soft)", stroke: "var(--info)", strokeWidth: 2 };
    case "capability":
      return { fill: "var(--ok-soft)", stroke: "var(--ok)", strokeWidth: 2 };
    case "data":
      return { fill: "var(--warn-soft)", stroke: "var(--warn)", strokeWidth: 2 };
    case "platform":
      return { fill: "var(--surface-2)", stroke: "var(--muted)", strokeWidth: 2, dash: "6 4" };
    case "domain":
      return {
        fill: "color-mix(in srgb, var(--accent-soft) 35%, transparent)",
        stroke: "var(--accent-strong)",
        strokeWidth: 2,
      };
    case "team":
      return {
        fill: "color-mix(in srgb, var(--info-soft) 35%, transparent)",
        stroke: "var(--info)",
        strokeWidth: 1.5,
        dash: "4 3",
      };
    case "external":
      return { fill: "var(--surface)", stroke: "var(--warn)", strokeWidth: 2, dash: "6 4" };
    default:
      return { fill: "var(--surface)", stroke: "var(--border-strong)", strokeWidth: 2 };
  }
}

function nodeStyle(shape: ShapeStyle, width: number, height: number): Record<string, string> {
  return {
    width: `${width}px`,
    height: `${height}px`,
    padding: `${PADDING_Y - shape.strokeWidth}px ${PADDING_X}px`,
    border: `${shape.strokeWidth}px ${shape.dash ? "dashed" : "solid"} ${shape.stroke}`,
    borderRadius: "12px",
    background: shape.fill,
    color: "var(--foreground)",
    fontFamily: "var(--font)",
    fontSize: `${NODE_FONT_SIZE}px`,
    lineHeight: `${NODE_LINE_HEIGHT}px`,
    whiteSpace: "pre",
  };
}

/** Name and `[Type · Sourcing · Phase]`, wrapped to the node width so ELK knows the real height. */
function labelLines(node: LayoutNode, phaseLabel: (phase: string) => string): string[] {
  const name = wrapText(node.label, MAX_LABEL_WIDTH, NODE_FONT_SIZE);
  if (node.subtitle !== undefined) {
    return [...name, ...wrapText(`[${node.subtitle}]`, MAX_LABEL_WIDTH, NODE_FONT_SIZE)];
  }
  const extras: string[] = [node.entity_type];
  if (node.sourcing) extras.push(node.sourcing);
  if (node.metadata?.service_type) extras.push(String(node.metadata.service_type));
  if (node.role === "external" && node.metadata?.domain_name) {
    extras.push(`Domain: ${String(node.metadata.domain_name)}`);
  }
  return [
    ...name,
    ...wrapText(`[${extras.join(" · ")} · ${phaseLabel(node.lifecycle_phase)}]`, MAX_LABEL_WIDTH, NODE_FONT_SIZE),
  ];
}

/**
 * Computes deterministic ELK layout for ARM diagrams and the capability graph,
 * optionally merging pinned coordinates by entity_id.
 */
export async function layoutArmDiagram(
  dto: DiagramInput,
  pinnedPositions?: Record<string, NodePositionDTO>,
  phaseLabel: (phase: string) => string = (phase) => phase,
): Promise<LayoutResult> {
  const nodeById = new Map<string, DiagramNodeDTO>();
  const childrenByParent = new Map<string, DiagramNodeDTO[]>();

  for (const n of dto.nodes) {
    nodeById.set(n.id, n);
  }
  for (const n of dto.nodes) {
    const parentId = n.parent_node_id && nodeById.has(n.parent_node_id) ? n.parent_node_id : ROOT_ID;
    const list = childrenByParent.get(parentId) ?? [];
    list.push(n);
    childrenByParent.set(parentId, list);
  }

  const linesById = new Map(dto.nodes.map((n) => [n.id, labelLines(n, phaseLabel)]));
  const textHeight = (id: string) => (linesById.get(id)?.length ?? 1) * NODE_LINE_HEIGHT;

  function isNested(id: string, ancestorId: string): boolean {
    for (let node = nodeById.get(id); node?.parent_node_id; node = nodeById.get(node.parent_node_id)) {
      if (node.parent_node_id === ancestorId) return true;
    }
    return false;
  }

  // Nesting already shows the relation between a container and its content.
  const visibleEdges = dto.edges.filter(
    (e) =>
      nodeById.has(e.source) &&
      nodeById.has(e.target) &&
      !isNested(e.source, e.target) &&
      !isNested(e.target, e.source),
  );
  const labelWidth = (label: string | undefined) => (label ? Math.ceil(measureText(label, EDGE_FONT_SIZE)) + 12 : 0);

  function toElk(node: DiagramNodeDTO): ElkNode {
    const kids = childrenByParent.get(node.id) ?? [];
    if (kids.length > 0) {
      return {
        id: node.id,
        layoutOptions: {
          "elk.padding": `[top=${textHeight(node.id) + 2 * PADDING_Y},left=20,bottom=20,right=20]`,
          "elk.spacing.nodeNode": "28",
        },
        children: kids.map(toElk),
      };
    }
    return {
      id: node.id,
      width: DEFAULT_WIDTH,
      height: textHeight(node.id) + 2 * PADDING_Y,
    };
  }

  const graph: ElkNode = {
    id: ROOT_ID,
    layoutOptions: {
      "elk.algorithm": "layered",
      "elk.direction": dto.scope === "product" ? "RIGHT" : "DOWN",
      "elk.hierarchyHandling": "INCLUDE_CHILDREN",
      "elk.spacing.nodeNode": "42",
      "elk.layered.spacing.nodeNodeBetweenLayers": "50",
      "elk.edgeRouting": "ORTHOGONAL",
      "elk.spacing.edgeNode": "20",
      "elk.spacing.edgeEdge": "16",
      "elk.layered.spacing.edgeNodeBetweenLayers": "20",
    },
    children: (childrenByParent.get(ROOT_ID) ?? []).map(toElk),
    edges: visibleEdges.map((e) => ({
      id: e.id,
      sources: [e.source],
      targets: [e.target],
      labels: e.label
        ? [
            {
              text: e.label,
              width: labelWidth(e.label),
              height: LABEL_HEIGHT,
              layoutOptions: { "elk.edgeLabels.inline": "true", "elk.edgeLabels.placement": "CENTER" },
            },
          ]
        : [],
    })),
  };

  const laidOut = await elk.layout(graph);

  const elkRects = absoluteRects(laidOut);
  const plannedRoutes = collectRoutes(laidOut, elkRects);

  const flowNodes: Node<ArmNodeData>[] = [];
  const newEntityIds: string[] = [];

  const corners: Point[] = [];

  function collect(elkNode: ElkNode, parentId?: string, offset: Point = { x: 0, y: 0 }) {
    let origin = offset;
    const meta = nodeById.get(elkNode.id);
    if (meta) {
      const pinned = pinnedPositions?.[meta.entity_id];
      if (pinnedPositions && !pinned) {
        newEntityIds.push(meta.entity_id);
      }
      const x = pinned ? pinned.x : (elkNode.x ?? 0);
      const y = pinned ? pinned.y : (elkNode.y ?? 0);
      const width = pinned?.width ?? elkNode.width ?? DEFAULT_WIDTH;
      const height = pinned?.height ?? elkNode.height ?? textHeight(meta.id) + 2 * PADDING_Y;

      origin = { x: offset.x + x, y: offset.y + y };
      corners.push(origin, { x: origin.x + width, y: origin.y + height });

      const shape = shapeForRole(meta.role);
      const lines = linesById.get(meta.id) ?? [meta.label];

      flowNodes.push({
        id: meta.id,
        position: { x, y },
        parentNode: parentId,
        extent: parentId ? "parent" : undefined,
        style: nodeStyle(shape, width, height),
        data: {
          label: lines.join("\n"),
          lines,
          shape,
          isContainer: Boolean(elkNode.children?.length),
          entityId: meta.entity_id,
          entityType: meta.entity_type,
          role: meta.role,
          lifecyclePhase: meta.lifecycle_phase,
        },
      });
    }

    for (const child of elkNode.children ?? []) {
      collect(child, meta?.id, origin);
    }
  }

  collect(laidOut);

  const flowEdges: Edge<ArmEdgeData>[] = visibleEdges.map((e) => ({
    id: e.id,
    type: "arm",
    source: e.source,
    target: e.target,
    label: e.label,
    zIndex: 1000,
    animated: e.is_cross_domain,
    data: {
      labelWidth: labelWidth(e.label),
      planned: plannedRoutes.get(e.id),
      ...(e.is_cross_domain
        ? { stroke: "var(--warn)", strokeWidth: 2, dash: "6 4" }
        : { stroke: "var(--muted)", strokeWidth: 1.5 }),
    },
  }));

  const left = Math.min(...corners.map((p) => p.x));
  const top = Math.min(...corners.map((p) => p.y));
  const bounds =
    corners.length === 0
      ? { x: 0, y: 0, width: 0, height: 0 }
      : {
          x: left,
          y: top,
          width: Math.max(...corners.map((p) => p.x)) - left,
          height: Math.max(...corners.map((p) => p.y)) - top,
        };

  return { nodes: flowNodes, edges: flowEdges, newEntityIds, bounds };
}

function absoluteRects(root: ElkNode): Map<string, Rect> {
  const rects = new Map<string, Rect>();
  const visit = (node: ElkNode, offset: Point) => {
    const rect = {
      x: offset.x + (node.x ?? 0),
      y: offset.y + (node.y ?? 0),
      width: node.width ?? 0,
      height: node.height ?? 0,
    };
    rects.set(node.id, rect);
    for (const child of node.children ?? []) visit(child, rect);
  };
  visit(root, { x: 0, y: 0 });
  return rects;
}

/** ELK reports edge coordinates relative to the edge's container node. */
function collectRoutes(root: ElkNode, rects: Map<string, Rect>): Map<string, PlannedRoute> {
  const routes = new Map<string, PlannedRoute>();
  for (const edge of root.edges ?? []) {
    const section = edge.sections?.[0];
    const source = rects.get(edge.sources[0]);
    const target = rects.get(edge.targets[0]);
    if (!section || !source || !target) continue;
    const origin = rects.get(edge.container ?? root.id) ?? { x: 0, y: 0 };
    const move = (p: Point) => ({ x: p.x + origin.x, y: p.y + origin.y });
    const label = edge.labels?.[0];
    routes.set(edge.id, {
      points: [section.startPoint, ...(section.bendPoints ?? []), section.endPoint].map(move),
      label: label && move({ x: (label.x ?? 0) + (label.width ?? 0) / 2, y: (label.y ?? 0) + (label.height ?? 0) / 2 }),
      source,
      target,
    });
  }
  return routes;
}
