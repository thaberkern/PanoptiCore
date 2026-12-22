import type { Edge, Node } from "@vue-flow/core";
import type { ChartNodeDTO } from "@/api/organization";
import type { PlannedRoute, Point, Rect } from "@/arm/geometry";
import type { ArmEdgeData, ArmNodeData, ShapeStyle } from "@/arm/layout";
import { NODE_FONT_SIZE, NODE_LINE_HEIGHT, wrapText } from "@/arm/text";

/** One line of a chart node; people and Fact Sheets are links. */
export interface ChartLine {
  text: string;
  tone?: "title" | "warn";
  employeeId?: string;
  componentId?: string;
}

export interface OrgNodeData extends ArmNodeData {
  content: (ChartLine & { key: string })[];
  dto: ChartNodeDTO;
  hasChildren: boolean;
  expanded: boolean;
}

export interface OrgLayout {
  /** `data` is always `OrgNodeData`; the type is the one `DiagramCanvas` expects. */
  nodes: Node<ArmNodeData>[];
  edges: Edge<ArmEdgeData>[];
  bounds: Rect;
}

export const ROOT = "";
/** Groups with more people start collapsed. */
const MAX_OPEN_CHILDREN = 40;
/** Above this size a filtered chart starts collapsed, too. */
const MAX_OPEN_NODES = 300;

const WIDTH = 250;
const PADDING_X = 14;
const PADDING_Y = 11;
const TOGGLE_HEIGHT = 24;
const TEXT_WIDTH = WIDTH - 2 * PADDING_X - 4;
const INDENT = 26;
const GAP_X = 32;
const GAP_Y = 14;
const LEVEL_GAP = 44;
const COLUMN_SIZE = 12;

export function childrenByParent(nodes: ChartNodeDTO[]): Map<string, ChartNodeDTO[]> {
  const children = new Map<string, ChartNodeDTO[]>();
  for (const node of nodes) {
    const list = children.get(node.parent_id ?? ROOT);
    if (list) list.push(node);
    else children.set(node.parent_id ?? ROOT, [node]);
  }
  return children;
}

/** Initially the first two levels are open, with a filter all paths to the matches. */
export function initialExpanded(nodes: ChartNodeDTO[], filtered: boolean): Set<string> {
  const children = childrenByParent(nodes);
  if (filtered && nodes.length <= MAX_OPEN_NODES) return new Set(children.keys());
  const expanded = new Set<string>();
  const open = (parent: string, level: number) => {
    for (const node of children.get(parent) ?? []) {
      const own = children.get(node.id)?.length ?? 0;
      if (own === 0 || own > MAX_OPEN_CHILDREN) continue;
      expanded.add(node.id);
      if (level < 2) open(node.id, level + 1);
    }
  };
  open(ROOT, 1);
  return expanded;
}

/** Visible nodes in display order with their level, for the list view. */
export function visibleRows(nodes: ChartNodeDTO[], expanded: Set<string>): { node: ChartNodeDTO; level: number }[] {
  const children = childrenByParent(nodes);
  const rows: { node: ChartNodeDTO; level: number }[] = [];
  const visit = (parent: string, level: number) => {
    for (const node of children.get(parent) ?? []) {
      rows.push({ node, level });
      if (expanded.has(node.id)) visit(node.id, level + 1);
    }
  };
  visit(ROOT, 0);
  return rows;
}

function shapeOf(node: ChartNodeDTO): ShapeStyle {
  const dash = node.matches || node.kind !== "employee" ? undefined : "4 3";
  switch (node.kind) {
    case "domain":
      return { fill: "var(--accent-soft)", stroke: "var(--accent-strong)", strokeWidth: 2 };
    case "capability":
      return { fill: "var(--ok-soft)", stroke: "var(--ok)", strokeWidth: 2 };
    case "product":
      return { fill: "var(--info-soft)", stroke: "var(--info)", strokeWidth: 1.5 };
    case "team":
      return { fill: "var(--surface-2)", stroke: "var(--muted)", strokeWidth: 1.5 };
    case "group":
      return { fill: "var(--surface-2)", stroke: "var(--warn)", strokeWidth: 1.5, dash: "6 4" };
    default:
      return { fill: "var(--surface)", stroke: "var(--border-strong)", strokeWidth: 1.5, dash };
  }
}

interface Block {
  width: number;
  /** Horizontal center of the node the block belongs to. */
  anchor: number;
  place(x: number, y: number): void;
}

/**
 * Compact tree: a node sits centered above its children. Children without visible
 * children of their own are stacked in columns, so large teams stay readable.
 */
export function layoutOrgChart(
  dtos: ChartNodeDTO[],
  expanded: Set<string>,
  describe: (node: ChartNodeDTO) => ChartLine[],
): OrgLayout {
  const children = childrenByParent(dtos);
  const nodes: Node<ArmNodeData>[] = [];
  const rects = new Map<string, Rect>();
  const routes: { source: string; target: string; points: Point[] }[] = [];

  const visibleChildren = (id: string) => (id === ROOT || expanded.has(id) ? (children.get(id) ?? []) : []);

  function build(dto: ChartNodeDTO): { height: number; put(x: number, y: number): void } {
    const hasChildren = (children.get(dto.id)?.length ?? 0) > 0;
    const content = describe(dto).flatMap((line, i) =>
      wrapText(line.text, TEXT_WIDTH, line.tone === "title" ? NODE_FONT_SIZE + 0.7 : NODE_FONT_SIZE).map((text, part) => ({
        ...line,
        text,
        key: `${i}-${part}`,
      })),
    );
    const height = content.length * NODE_LINE_HEIGHT + 2 * PADDING_Y + (hasChildren ? TOGGLE_HEIGHT : 0);
    const shape = shapeOf(dto);
    return {
      height,
      put(x, y) {
        rects.set(dto.id, { x, y, width: WIDTH, height });
        nodes.push({
          id: dto.id,
          type: "custom",
          position: { x, y },
          draggable: false,
          style: { width: `${WIDTH}px`, height: `${height}px` },
          data: {
            label: dto.name,
            lines: content.map((line) => line.text),
            content,
            shape,
            isContainer: hasChildren,
            entityId: dto.entity_id ?? "",
            entityType: dto.kind,
            role: dto.kind,
            lifecyclePhase: "",
            dto,
            hasChildren,
            expanded: expanded.has(dto.id),
          } as OrgNodeData,
        });
      },
    };
  }

  /** Places the children of a node below it and connects them. */
  function childBlocks(parentId: string): { width: number; place(x: number, y: number, from?: Point): void } {
    const all = visibleChildren(parentId);
    const leaves = all.filter((node) => visibleChildren(node.id).length === 0);
    const blocks: { width: number; place(x: number, y: number, from?: Point): void }[] = [];
    for (const node of all) {
      if (leaves.includes(node)) continue;
      const block = subtree(node);
      blocks.push({
        width: block.width,
        place(x, y, from) {
          block.place(x, y);
          if (!from) return;
          const to = { x: x + block.anchor, y };
          const middle = y - LEVEL_GAP / 2;
          const points =
            Math.abs(from.x - to.x) < 1 ? [from, to] : [from, { x: from.x, y: middle }, { x: to.x, y: middle }, to];
          routes.push({ source: parentId, target: node.id, points });
        },
      });
    }
    for (let i = 0; i < leaves.length; i += COLUMN_SIZE) {
      const column = leaves.slice(i, i + COLUMN_SIZE).map((dto) => ({ dto, box: build(dto) }));
      blocks.push({
        width: WIDTH + (parentId === ROOT ? 0 : INDENT),
        place(x, y, from) {
          let top = y;
          for (const { dto, box } of column) {
            box.put(from ? x + INDENT : x, top);
            if (from) {
              const trunk = x + INDENT / 2;
              const center = top + box.height / 2;
              routes.push({
                source: parentId,
                target: dto.id,
                points: [
                  from,
                  { x: from.x, y: y - LEVEL_GAP / 2 },
                  { x: trunk, y: y - LEVEL_GAP / 2 },
                  { x: trunk, y: center },
                  { x: x + INDENT, y: center },
                ],
              });
            }
            top += box.height + GAP_Y;
          }
        },
      });
    }
    return {
      width: blocks.reduce((sum, block) => sum + block.width, 0) + Math.max(0, blocks.length - 1) * GAP_X,
      place(x, y, from) {
        let left = x;
        for (const block of blocks) {
          block.place(left, y, from);
          left += block.width + GAP_X;
        }
      },
    };
  }

  function subtree(dto: ChartNodeDTO): Block {
    const box = build(dto);
    const below = childBlocks(dto.id);
    const width = Math.max(WIDTH, below.width);
    return {
      width,
      anchor: width / 2,
      place(x, y) {
        box.put(x + (width - WIDTH) / 2, y);
        below.place(x + (width - below.width) / 2, y + box.height + LEVEL_GAP, { x: x + width / 2, y: y + box.height });
      },
    };
  }

  childBlocks(ROOT).place(0, 0);

  const edges: Edge<ArmEdgeData>[] = routes.map(({ source, target, points }) => ({
    id: `edge:${target}`,
    type: "arm",
    source,
    target,
    data: {
      labelWidth: 0,
      stroke: "var(--border-strong)",
      strokeWidth: 1.5,
      planned: { points, source: rects.get(source), target: rects.get(target) } as PlannedRoute,
    },
  }));
  const all = [...rects.values()];
  const bounds = {
    x: 0,
    y: 0,
    width: Math.max(0, ...all.map((r) => r.x + r.width)),
    height: Math.max(0, ...all.map((r) => r.y + r.height)),
  };
  return { nodes, edges, bounds };
}

/** Moves the layout so that a node stays where it was before expanding or collapsing it. */
export function keepInPlace(layout: OrgLayout, id: string, before: Point | undefined): OrgLayout {
  const now = layout.nodes.find((node) => node.id === id)?.position;
  if (!now || !before) return layout;
  const move = <T extends Point>(p: T): T => ({ ...p, x: p.x + before.x - now.x, y: p.y + before.y - now.y });
  return {
    nodes: layout.nodes.map((node) => ({ ...node, position: move(node.position) })),
    edges: layout.edges.map((edge) => {
      const planned = edge.data?.planned;
      if (!edge.data || !planned) return edge;
      return {
        ...edge,
        data: {
          ...edge.data,
          planned: { points: planned.points.map(move), source: move(planned.source), target: move(planned.target) },
        },
      };
    }),
    bounds: move(layout.bounds),
  };
}
