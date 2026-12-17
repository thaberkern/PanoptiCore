import type { Edge, Node } from "@vue-flow/core";
import ELK, { type ElkNode } from "elkjs/lib/elk.bundled.js";
import type { AutoDiagramDTO, DiagramNodeDTO, NodePositionDTO } from "@/api/client";

const elk = new ELK();

const DEFAULT_WIDTH = 220;
const DEFAULT_HEIGHT = 76;

export interface LayoutResult {
  nodes: Node[];
  edges: Edge[];
  newEntityIds: string[];
}

function nodeStyleForRole(node: DiagramNodeDTO): Record<string, string> {
  const base: Record<string, string> = {
    borderRadius: "var(--onyx-radius-md)",
    padding: "10px 14px",
    fontFamily: "var(--onyx-font-family-paragraph), sans-serif",
    fontSize: "0.85rem",
    color: "var(--onyx-color-text-icons-neutral-intense)",
    background: "var(--onyx-color-base-background-blank)",
    border: "2px solid var(--onyx-color-component-border-neutral)",
  };

  switch (node.role) {
    case "root":
      return {
        ...base,
        border: "2px solid var(--onyx-color-base-primary-500)",
        background: "var(--onyx-color-base-primary-100)",
      };
    case "service":
      return {
        ...base,
        border: "2px solid var(--onyx-color-base-info-500)",
        background: "var(--onyx-color-base-info-100)",
      };
    case "capability":
      return {
        ...base,
        border: "2px solid var(--onyx-color-base-success-500)",
        background: "var(--onyx-color-base-success-100)",
      };
    case "data":
      return {
        ...base,
        border: "2px solid var(--onyx-color-base-warning-500)",
        background: "var(--onyx-color-base-warning-100)",
      };
    case "platform":
      return {
        ...base,
        border: "2px dashed var(--onyx-color-text-icons-neutral-medium)",
        background: "var(--onyx-color-base-background-tinted)",
      };
    case "domain":
      return {
        ...base,
        border: "2px solid var(--onyx-color-base-primary-500)",
        background: "color-mix(in srgb, var(--onyx-color-base-primary-100) 35%, transparent)",
      };
    case "team":
      return {
        ...base,
        border: "1.5px dashed var(--onyx-color-base-info-500)",
        background: "color-mix(in srgb, var(--onyx-color-base-info-100) 35%, transparent)",
      };
    case "external":
      return {
        ...base,
        border: "2px dashed var(--onyx-color-base-warning-500)",
        background: "var(--onyx-color-base-background-blank)",
      };
    default:
      return base;
  }
}

function buildLabel(node: DiagramNodeDTO): string {
  const extras: string[] = [node.entity_type];
  if (node.sourcing) extras.push(node.sourcing);
  if (node.metadata?.service_type) extras.push(String(node.metadata.service_type));
  if (node.role === "external" && node.metadata?.domain_name) {
    extras.push(`Domain: ${String(node.metadata.domain_name)}`);
  }
  return `${node.label}\n[${extras.join(" · ")} · ${node.lifecycle_phase}]`;
}

/**
 * Computes deterministic ELK layout for Product & Domain ARM diagrams,
 * optionally merging pinned coordinates by entity_id.
 */
export async function layoutArmDiagram(
  dto: AutoDiagramDTO,
  pinnedPositions?: Record<string, NodePositionDTO>,
): Promise<LayoutResult> {
  const nodeById = new Map<string, DiagramNodeDTO>();
  const childrenByParent = new Map<string, DiagramNodeDTO[]>();

  for (const n of dto.nodes) {
    nodeById.set(n.id, n);
  }
  for (const n of dto.nodes) {
    const parentId = n.parent_node_id && nodeById.has(n.parent_node_id) ? n.parent_node_id : "__root__";
    const list = childrenByParent.get(parentId) ?? [];
    list.push(n);
    childrenByParent.set(parentId, list);
  }

  function toElk(node: DiagramNodeDTO): ElkNode {
    const kids = childrenByParent.get(node.id) ?? [];
    if (kids.length > 0) {
      return {
        id: node.id,
        layoutOptions: {
          "elk.padding": "[top=44,left=20,bottom=20,right=20]",
          "elk.spacing.nodeNode": "28",
        },
        children: kids.map(toElk),
      };
    }
    return {
      id: node.id,
      width: DEFAULT_WIDTH,
      height: DEFAULT_HEIGHT,
    };
  }

  const graph: ElkNode = {
    id: "root",
    layoutOptions: {
      "elk.algorithm": "layered",
      "elk.direction": dto.scope === "product" ? "RIGHT" : "DOWN",
      "elk.hierarchyHandling": "INCLUDE_CHILDREN",
      "elk.spacing.nodeNode": "42",
      "elk.layered.spacing.nodeNodeBetweenLayers": "70",
    },
    children: (childrenByParent.get("__root__") ?? []).map(toElk),
    edges: dto.edges
      .filter((e) => nodeById.has(e.source) && nodeById.has(e.target))
      .map((e) => ({
        id: e.id,
        sources: [e.source],
        targets: [e.target],
      })),
  };

  const laidOut = await elk.layout(graph);

  const flowNodes: Node[] = [];
  const newEntityIds: string[] = [];

  function collect(elkNode: ElkNode, parentId?: string) {
    const meta = nodeById.get(elkNode.id);
    if (meta) {
      const pinned = pinnedPositions?.[meta.entity_id];
      if (pinnedPositions && !pinned) {
        newEntityIds.push(meta.entity_id);
      }
      const x = pinned ? pinned.x : (elkNode.x ?? 0);
      const y = pinned ? pinned.y : (elkNode.y ?? 0);
      const width = pinned?.width ?? elkNode.width ?? DEFAULT_WIDTH;
      const height = pinned?.height ?? elkNode.height ?? DEFAULT_HEIGHT;

      const style = nodeStyleForRole(meta);
      if (elkNode.children && elkNode.children.length > 0) {
        style.width = `${width}px`;
        style.height = `${height}px`;
      } else {
        style.width = `${width}px`;
      }

      flowNodes.push({
        id: meta.id,
        position: { x, y },
        parentNode: parentId,
        extent: parentId ? "parent" : undefined,
        style,
        data: {
          label: buildLabel(meta),
          entityId: meta.entity_id,
          entityType: meta.entity_type,
          role: meta.role,
          lifecyclePhase: meta.lifecycle_phase,
        },
      });
    }

    for (const child of elkNode.children ?? []) {
      collect(child, meta ? meta.id : undefined);
    }
  }

  collect(laidOut);

  const flowEdges: Edge[] = dto.edges
    .filter((e) => nodeById.has(e.source) && nodeById.has(e.target))
    .map((e) => ({
      id: e.id,
      source: e.source,
      target: e.target,
      label: e.label,
      animated: e.is_cross_domain,
      style: e.is_cross_domain
        ? { stroke: "var(--onyx-color-base-warning-500)", strokeWidth: 2, strokeDasharray: "6 4" }
        : { stroke: "var(--onyx-color-text-icons-neutral-medium)", strokeWidth: 1.5 },
    }));

  return { nodes: flowNodes, edges: flowEdges, newEntityIds };
}
