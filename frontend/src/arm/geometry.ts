export interface Point {
  x: number;
  y: number;
}

export interface Rect extends Point {
  width: number;
  height: number;
}

/** Edge route computed by ELK, valid as long as both ends stay where ELK placed them. */
export interface PlannedRoute {
  points: Point[];
  label?: Point;
  source: Rect;
  target: Rect;
}

export interface EdgeInput {
  id: string;
  source: string;
  target: string;
  labelWidth: number;
  planned?: PlannedRoute;
}

export interface NodeBox extends Rect {
  id: string;
  parentId?: string;
}

export interface EdgeRoute {
  points: Point[];
  path: string;
  label: Point;
}

export const LABEL_HEIGHT = 20;

const CORNER_RADIUS = 8;
const LABEL_POSITIONS = [0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8];

function sameRect(a: Rect, b: Rect): boolean {
  return (
    Math.abs(a.x - b.x) < 1 &&
    Math.abs(a.y - b.y) < 1 &&
    Math.abs(a.width - b.width) < 1 &&
    Math.abs(a.height - b.height) < 1
  );
}

export function intersects(a: Rect, b: Rect): boolean {
  return a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;
}

export function labelRect(center: Point, width: number): Rect {
  return { x: center.x - width / 2, y: center.y - LABEL_HEIGHT / 2, width, height: LABEL_HEIGHT };
}

/** SVG path through the points with rounded corners. */
export function roundedPath(points: Point[]): string {
  if (points.length === 0) return "";
  const n = (value: number) => Number(value.toFixed(1));
  let path = `M${n(points[0].x)},${n(points[0].y)}`;
  for (let i = 1; i < points.length - 1; i++) {
    const [prev, corner, next] = [points[i - 1], points[i], points[i + 1]];
    const before = Math.hypot(corner.x - prev.x, corner.y - prev.y);
    const after = Math.hypot(next.x - corner.x, next.y - corner.y);
    if (before === 0 || after === 0) continue;
    const r = Math.min(CORNER_RADIUS, before / 2, after / 2);
    path += ` L${n(corner.x - ((corner.x - prev.x) / before) * r)},${n(corner.y - ((corner.y - prev.y) / before) * r)}`;
    path += ` Q${n(corner.x)},${n(corner.y)} ${n(corner.x + ((next.x - corner.x) / after) * r)},${n(corner.y + ((next.y - corner.y) / after) * r)}`;
  }
  const last = points[points.length - 1];
  return `${path} L${n(last.x)},${n(last.y)}`;
}

function pointAt(points: Point[], share: number): Point {
  const lengths = points.slice(1).map((p, i) => Math.hypot(p.x - points[i].x, p.y - points[i].y));
  let rest = lengths.reduce((sum, length) => sum + length, 0) * share;
  for (let i = 0; i < lengths.length; i++) {
    if (rest <= lengths[i] && lengths[i] > 0) {
      const f = rest / lengths[i];
      return {
        x: points[i].x + (points[i + 1].x - points[i].x) * f,
        y: points[i].y + (points[i + 1].y - points[i].y) * f,
      };
    }
    rest -= lengths[i];
  }
  return points[points.length - 1];
}

type Side = "left" | "right" | "top" | "bottom";

/** Sides that face each other, chosen by the larger gap between the two boxes. */
function facingSides(a: Rect, b: Rect): [Side, Side] {
  const gapX = Math.max(b.x - (a.x + a.width), a.x - (b.x + b.width));
  const gapY = Math.max(b.y - (a.y + a.height), a.y - (b.y + b.height));
  if (gapX >= gapY) {
    return a.x + a.width / 2 <= b.x + b.width / 2 ? ["right", "left"] : ["left", "right"];
  }
  return a.y + a.height / 2 <= b.y + b.height / 2 ? ["bottom", "top"] : ["top", "bottom"];
}

function anchor(rect: Rect, side: Side, share: number): Point {
  if (side === "left" || side === "right") {
    return { x: side === "left" ? rect.x : rect.x + rect.width, y: rect.y + rect.height * share };
  }
  return { x: rect.x + rect.width * share, y: side === "top" ? rect.y : rect.y + rect.height };
}

function isAncestor(boxes: Map<string, NodeBox>, ancestorId: string, id: string): boolean {
  for (let box = boxes.get(id); box?.parentId; box = boxes.get(box.parentId)) {
    if (box.parentId === ancestorId) return true;
  }
  return false;
}

/**
 * Routes for all edges. Uses the ELK route while both ends are unmoved; otherwise
 * the edge connects the facing sides directly, with ends spread along each side.
 */
export function routeEdges(nodes: NodeBox[], edges: EdgeInput[]): Map<string, EdgeRoute> {
  const boxes = new Map(nodes.map((node) => [node.id, node]));
  const routes = new Map<string, EdgeRoute>();
  const labels: Rect[] = [];
  const free: { edge: EdgeInput; source: NodeBox; target: NodeBox; sides: [Side, Side] }[] = [];

  for (const edge of edges) {
    const source = boxes.get(edge.source);
    const target = boxes.get(edge.target);
    if (!source || !target) continue;
    const planned = edge.planned;
    if (planned && sameRect(planned.source, source) && sameRect(planned.target, target)) {
      const label = planned.label ?? pointAt(planned.points, 0.5);
      routes.set(edge.id, { points: planned.points, path: roundedPath(planned.points), label });
      labels.push(labelRect(label, edge.labelWidth));
    } else {
      free.push({ edge, source, target, sides: facingSides(source, target) });
    }
  }

  // Ends sharing one side of a node are ordered by the position of the opposite node.
  const ends = new Map<string, { key: string; order: number }[]>();
  const addEnd = (key: string, box: NodeBox, side: Side, other: NodeBox) => {
    const order = side === "left" || side === "right" ? other.y + other.height / 2 : other.x + other.width / 2;
    const list = ends.get(`${box.id}|${side}`) ?? [];
    list.push({ key, order });
    ends.set(`${box.id}|${side}`, list);
  };
  for (const { edge, source, target, sides } of free) {
    addEnd(`${edge.id}|s`, source, sides[0], target);
    addEnd(`${edge.id}|t`, target, sides[1], source);
  }
  const shares = new Map<string, number>();
  for (const list of ends.values()) {
    list.sort((a, b) => a.order - b.order || a.key.localeCompare(b.key));
    list.forEach((end, i) => shares.set(end.key, (i + 1) / (list.length + 1)));
  }

  for (const { edge, source, target, sides } of free) {
    const from = anchor(source, sides[0], shares.get(`${edge.id}|s`) ?? 0.5);
    const to = anchor(target, sides[1], shares.get(`${edge.id}|t`) ?? 0.5);
    const horizontal = sides[0] === "left" || sides[0] === "right";
    const aligned = horizontal ? Math.abs(from.y - to.y) < 1 : Math.abs(from.x - to.x) < 1;
    const points = aligned
      ? [from, to]
      : horizontal
        ? [from, { x: (from.x + to.x) / 2, y: from.y }, { x: (from.x + to.x) / 2, y: to.y }, to]
        : [from, { x: from.x, y: (from.y + to.y) / 2 }, { x: to.x, y: (from.y + to.y) / 2 }, to];

    const obstacles = nodes.filter(
      (node) => !isAncestor(boxes, node.id, edge.source) && !isAncestor(boxes, node.id, edge.target),
    );
    const candidates = LABEL_POSITIONS.map((share) => pointAt(points, share));
    const label =
      candidates.find((point) => {
        const rect = labelRect(point, edge.labelWidth);
        return ![...obstacles, ...labels].some((other) => intersects(rect, other));
      }) ?? candidates[0];
    labels.push(labelRect(label, edge.labelWidth));
    routes.set(edge.id, { points, path: roundedPath(points), label });
  }

  return routes;
}
