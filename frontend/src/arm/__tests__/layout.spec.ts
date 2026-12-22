import { describe, expect, it } from "vitest";
import type { AutoDiagramDTO, DiagramNodeDTO } from "@/api/client";
import { buildArmSvg } from "@/arm/exportSvg";
import { intersects, labelRect, type NodeBox, type Point, type Rect, routeEdges } from "@/arm/geometry";
import { layoutArmDiagram, type LayoutResult } from "@/arm/layout";

const node = (id: string, role: string, parent?: string) =>
  ({
    id,
    entity_id: `entity-${id}`,
    entity_type: "Application",
    label: `Node ${id}`,
    role,
    parent_node_id: parent,
    lifecycle_phase: "Active",
    sourcing: "MAKE",
  }) as DiagramNodeDTO;

const edge = (source: string, target: string, label: string) => ({
  id: `${source}-${target}`,
  relation_id: "r",
  source,
  target,
  relation_type: "X",
  label,
  is_cross_domain: false,
});

const dto = {
  scope: "product",
  root_id: "root",
  root_name: "Root",
  generated_at: "2026-12-22T00:00:00Z",
  nodes: [
    node("root", "root"),
    node("api", "service", "root"),
    node("consumer", "consumer"),
    node("data", "data"),
    node("cap", "capability"),
    node("plat", "platform"),
  ],
  edges: [
    edge("root", "api", "implements"),
    edge("consumer", "api", "consumes"),
    edge("root", "data", "owns"),
    edge("root", "cap", "realizes"),
    edge("root", "plat", "runs on"),
  ],
  source_versions: {},
} as unknown as AutoDiagramDTO;

function boxesOf(layout: LayoutResult): NodeBox[] {
  const boxes = new Map<string, NodeBox>();
  for (const n of layout.nodes) {
    const parent = n.parentNode ? boxes.get(n.parentNode) : undefined;
    const style = n.style as Record<string, string>;
    boxes.set(n.id, {
      id: n.id,
      parentId: n.parentNode,
      x: n.position.x + (parent?.x ?? 0),
      y: n.position.y + (parent?.y ?? 0),
      width: parseFloat(style.width),
      height: parseFloat(style.height),
    });
  }
  return [...boxes.values()];
}

const inputs = (layout: LayoutResult) =>
  layout.edges.map((e) => ({
    id: e.id,
    source: e.source,
    target: e.target,
    labelWidth: e.data?.labelWidth ?? 0,
    planned: e.data?.planned,
  }));

function onBorder(p: Point, r: Rect): boolean {
  const near = (a: number, b: number) => Math.abs(a - b) < 1.5;
  const insideX = p.x >= r.x - 1.5 && p.x <= r.x + r.width + 1.5;
  const insideY = p.y >= r.y - 1.5 && p.y <= r.y + r.height + 1.5;
  return ((near(p.x, r.x) || near(p.x, r.x + r.width)) && insideY) || ((near(p.y, r.y) || near(p.y, r.y + r.height)) && insideX);
}

/** Checks ends on the borders, and labels clear of each other and of unrelated nodes. */
function expectClean(boxes: NodeBox[], layout: LayoutResult) {
  const byId = new Map(boxes.map((b) => [b.id, b]));
  const routes = routeEdges(boxes, inputs(layout));
  expect(routes.size).toBe(layout.edges.length);
  const labels: Rect[] = [];
  for (const e of inputs(layout)) {
    const route = routes.get(e.id)!;
    expect(onBorder(route.points[0], byId.get(e.source)!)).toBe(true);
    expect(onBorder(route.points[route.points.length - 1], byId.get(e.target)!)).toBe(true);
    const label = labelRect(route.label, e.labelWidth);
    expect(labels.some((other) => intersects(label, other))).toBe(false);
    expect(boxes.filter((b) => b.id !== "root" && intersects(label, b))).toEqual([]);
    labels.push(label);
  }
}

describe("ARM layout and routing", () => {
  it("keeps edges on node borders and labels free of overlaps", async () => {
    const layout = await layoutArmDiagram(dto);
    expectClean(boxesOf(layout), layout);
  });

  it("reports the area covered by all nodes", async () => {
    const layout = await layoutArmDiagram(dto, { "entity-data": { x: 900, y: -50 } });
    expect(layout.bounds.y).toBe(-50);
    expect(layout.bounds.x + layout.bounds.width).toBe(900 + 220);
  });

  it("omits the edge between a container and its content", async () => {
    const layout = await layoutArmDiagram(dto);
    expect(layout.edges.map((e) => e.id)).not.toContain("root-api");
  });

  it("leaves room for the container label above its children", async () => {
    const layout = await layoutArmDiagram(dto);
    const root = layout.nodes.find((n) => n.id === "root")!;
    const child = layout.nodes.find((n) => n.id === "api")!;
    expect(child.position.y).toBeGreaterThanOrEqual(12 + root.data!.lines.length * 18);
  });

  it("reroutes edges when a node was moved", async () => {
    const layout = await layoutArmDiagram(dto);
    const boxes = boxesOf(layout).map((b) => (b.id === "data" ? { ...b, x: b.x + 90, y: b.y - 260 } : b));
    expectClean(boxes, layout);
  });

  it("exports nodes, edges, labels and resolved colors", async () => {
    const layout = await layoutArmDiagram(dto);
    const boxes = boxesOf(layout);
    const routes = routeEdges(boxes, inputs(layout));
    const svg = buildArmSvg({
      nodes: layout.nodes.map((n, i) => ({ ...boxes[i], ...n.data! })),
      edges: layout.edges.map((e) => ({ ...e.data!, route: routes.get(e.id)!, label: String(e.label) })),
      footer: ["A & B"],
      resolveColor: () => ({ color: "#123456", opacity: 0.5 }),
    });
    expect(svg.match(/<path /g)).toHaveLength(4);
    for (const text of ["consumes", "owns", "realizes", "runs on", "Node api", "A &amp; B"]) expect(svg).toContain(text);
    expect(svg).toContain('fill="#123456" fill-opacity="0.5"');
    expect(svg).not.toContain("var(");
  });
});
