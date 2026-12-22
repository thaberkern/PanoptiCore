import type { EdgeRoute, NodeBox } from "@/arm/geometry";
import { LABEL_HEIGHT, labelRect } from "@/arm/geometry";
import type { ShapeStyle } from "@/arm/layout";
import { EDGE_FONT_SIZE, measureText, NODE_FONT_SIZE, NODE_LINE_HEIGHT } from "@/arm/text";

export interface SvgColor {
  color: string;
  opacity: number;
}

export interface SvgNode extends NodeBox {
  lines: string[];
  shape: ShapeStyle;
  isContainer: boolean;
}

export interface SvgEdge {
  route: EdgeRoute;
  label: string;
  labelWidth: number;
  stroke: string;
  strokeWidth: number;
  dash?: string;
}

export interface ArmSvgInput {
  /** Parents before their children. */
  nodes: SvgNode[];
  edges: SvgEdge[];
  footer: string[];
  resolveColor: (cssColor: string) => SvgColor;
}

const PADDING = 40;
const FOOTER_LINE = 16;
const FONT = "Geist, system-ui, -apple-system, 'Segoe UI', sans-serif";

export function escapeXml(text: string): string {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

/** Resolves CSS variables and color functions to hex plus opacity, as many SVG tools know neither. */
export function resolveCssColor(cssColor: string): SvgColor {
  const probe = document.createElement("span");
  probe.style.color = cssColor;
  document.body.appendChild(probe);
  const computed = getComputedStyle(probe).color;
  probe.remove();
  const context = document.createElement("canvas").getContext("2d");
  if (!context) return { color: computed, opacity: 1 };
  context.fillStyle = computed;
  context.fillRect(0, 0, 1, 1);
  const [r, g, b, a] = context.getImageData(0, 0, 1, 1).data;
  const color = `#${[r, g, b].map((value) => value.toString(16).padStart(2, "0")).join("")}`;
  return { color, opacity: Number((a / 255).toFixed(2)) };
}

/** Standalone SVG of the diagram with the geometry and colors shown on screen. */
export function buildArmSvg({ nodes, edges, footer, resolveColor }: ArmSvgInput): string {
  const paint = (attribute: "fill" | "stroke", cssColor: string) => {
    const { color, opacity } = resolveColor(cssColor);
    return `${attribute}="${color}"${opacity < 1 ? ` ${attribute}-opacity="${opacity}"` : ""}`;
  };

  const xs: number[] = [];
  const ys: number[] = [];
  for (const node of nodes) {
    xs.push(node.x, node.x + node.width);
    ys.push(node.y, node.y + node.height);
  }
  for (const { route, labelWidth } of edges) {
    const label = labelRect(route.label, labelWidth);
    xs.push(label.x, label.x + label.width, ...route.points.map((p) => p.x));
    ys.push(label.y, label.y + label.height, ...route.points.map((p) => p.y));
  }
  const minX = Math.floor(Math.min(...xs, Infinity) - PADDING);
  const minY = Math.floor(Math.min(...ys, Infinity) - PADDING);
  const footerWidth = Math.max(0, ...footer.map((line) => measureText(line, EDGE_FONT_SIZE))) + 2 * PADDING;
  const width = Math.ceil(Math.max(Math.max(...xs) + PADDING - minX, footerWidth));
  const diagramHeight = Math.ceil(Math.max(...ys) + PADDING - minY);
  const height = diagramHeight + footer.length * FOOTER_LINE + 12;

  const nodeSvg = nodes.map((node) => {
    const { fill, stroke, strokeWidth, dash } = node.shape;
    const inset = strokeWidth / 2;
    const textTop = node.isContainer
      ? node.y + 12
      : node.y + (node.height - node.lines.length * NODE_LINE_HEIGHT) / 2;
    const centerX = node.x + node.width / 2;
    const lines = node.lines
      .map((line, i) => `<tspan x="${centerX}" y="${textTop + i * NODE_LINE_HEIGHT + 13}">${escapeXml(line)}</tspan>`)
      .join("");
    return (
      `<rect x="${node.x + inset}" y="${node.y + inset}" width="${node.width - strokeWidth}" height="${node.height - strokeWidth}" rx="11" ` +
      `${paint("fill", fill)} ${paint("stroke", stroke)} stroke-width="${strokeWidth}"${dash ? ` stroke-dasharray="${dash}"` : ""} />` +
      `<text font-size="${NODE_FONT_SIZE}" text-anchor="middle" ${paint("fill", "var(--foreground)")}>${lines}</text>`
    );
  });

  const edgeSvg = edges.map(
    ({ route, stroke, strokeWidth, dash }) =>
      `<path d="${route.path}" fill="none" ${paint("stroke", stroke)} stroke-width="${strokeWidth}"${dash ? ` stroke-dasharray="${dash}"` : ""} />`,
  );

  const labelSvg = edges
    .filter((edge) => edge.label)
    .map(({ route, label, labelWidth }) => {
      const rect = labelRect(route.label, labelWidth);
      return (
        `<rect x="${rect.x}" y="${rect.y}" width="${rect.width}" height="${LABEL_HEIGHT}" rx="4" ${paint("fill", "var(--surface-2)")} />` +
        `<text x="${route.label.x}" y="${route.label.y + 4}" font-size="${EDGE_FONT_SIZE}" text-anchor="middle" ${paint("fill", "var(--muted)")}>${escapeXml(label)}</text>`
      );
    });

  const footerSvg = footer.map(
    (line, i) =>
      `<text x="${minX + PADDING}" y="${minY + diagramHeight + i * FOOTER_LINE + 4}" font-size="${EDGE_FONT_SIZE}" ${paint("fill", "var(--muted)")}>${escapeXml(line)}</text>`,
  );

  return `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="${minX} ${minY} ${width} ${height}" font-family="${FONT}">
<rect x="${minX}" y="${minY}" width="${width}" height="${height}" ${paint("fill", "var(--surface)")} />
${[...nodeSvg, ...edgeSvg, ...labelSvg, ...footerSvg].join("\n")}
</svg>
`;
}
