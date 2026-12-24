import type { LifecyclePhase } from "@/api/client";
import type { ChangeKind, PlannedChangeDTO, RoadmapItemDTO, ScenarioStatus } from "@/api/roadmap";
import type { StatusColor } from "@/components/ui/types";

/** Types with a lifecycle on the roadmap, same list as in the backend. */
export const PLANNED_TYPES = ["Application", "Product", "Service", "SoftwareComponent", "MicroComponent", "ITComponent", "DataObject"];
export const CHANGE_KINDS: ChangeKind[] = ["introduce", "change", "replace", "retire"];
export const INITIATIVE_STATUS = ["Idea", "Planned", "Running", "Completed", "Stopped"];
export const LIFECYCLE_KEYS: { key: string; phase: LifecyclePhase }[] = [
  { key: "plan", phase: "Plan" },
  { key: "phase_in", phase: "PhaseIn" },
  { key: "active", phase: "Active" },
  { key: "phase_out", phase: "PhaseOut" },
  { key: "end_of_life", phase: "EndOfLife" },
];

export function initiativeColor(status: string): StatusColor {
  if (status === "Running") return "info";
  if (status === "Completed") return "success";
  return status === "Stopped" ? "danger" : "neutral";
}

export function scenarioColor(status: ScenarioStatus): StatusColor {
  if (status === "Approved") return "success";
  if (status === "Rejected") return "danger";
  return status === "InReview" ? "info" : "neutral";
}

/** Today as a local ISO day. */
export function today(): string {
  const now = new Date();
  return new Date(now.getTime() - now.getTimezoneOffset() * 60_000).toISOString().slice(0, 10);
}

export function addDays(day: string, days: number): string {
  return new Date(Date.parse(day) + days * 86_400_000).toISOString().slice(0, 10);
}

export type GroupKey = "none" | "domain" | "capability" | "product" | "initiative";
export interface ItemGroup {
  id: string;
  name: string;
  items: RoadmapItemDTO[];
}

/** Groups the items. An item appears in every group it belongs to. */
export function groupItems(items: RoadmapItemDTO[], by: GroupKey, names: Map<string, string>, without: string): ItemGroup[] {
  if (by === "none") return [{ id: "", name: "", items }];
  const field = { domain: "domains", capability: "capabilities", product: "products", initiative: "initiatives" } as const;
  const groups = new Map<string, RoadmapItemDTO[]>();
  for (const item of items) {
    const ids = item[field[by]];
    for (const id of ids.length > 0 ? ids : [""]) groups.set(id, [...(groups.get(id) ?? []), item]);
  }
  return [...groups]
    .map(([id, list]) => ({ id, name: id ? (names.get(id) ?? id) : without, items: list }))
    .sort((a, b) => Number(!a.id) - Number(!b.id) || a.name.localeCompare(b.name));
}

export type Zoom = "quarter" | "year";
export const ROW_HEIGHT = 32;
export const GROUP_HEIGHT = 30;
export const AXIS_HEIGHT = 40;

export interface TimelineRow {
  key: string;
  y: number;
  item: RoadmapItemDTO;
  bars: { x: number; width: number; phase: LifecyclePhase; from: string; to: string }[];
  markers: { x: number; change: PlannedChangeDTO }[];
}
export interface TimelineLayout {
  width: number;
  height: number;
  todayX: number;
  ticks: { x: number; label: string; strong: boolean }[];
  heads: { y: number; id: string; name: string; count: number }[];
  rows: TimelineRow[];
  links: { key: string; path: string }[];
}

/** Positions of all marks of the timeline, shared by the page and the SVG export. */
export function layoutTimeline(groups: ItemGroup[], day: string, zoom: Zoom): TimelineLayout {
  const year = Number(day.slice(0, 4));
  const [first, last, perYear] = zoom === "quarter" ? [year - 1, year + 3, 320] : [year - 3, year + 8, 110];
  const width = (last - first + 1) * perYear;
  const start = Date.UTC(first, 0, 1);
  const span = Date.UTC(last + 1, 0, 1) - start;
  const x = (iso: string) => Math.max(0, Math.min(width, ((Date.parse(iso) - start) / span) * width));

  const ticks: TimelineLayout["ticks"] = [];
  for (let y = first; y <= last; y++) {
    ticks.push({ x: x(`${y}-01-01`), label: String(y), strong: true });
    if (zoom === "quarter") {
      for (const [i, month] of ["04", "07", "10"].entries()) ticks.push({ x: x(`${y}-${month}-01`), label: `Q${i + 2}`, strong: false });
    }
  }

  const heads: TimelineLayout["heads"] = [];
  const rows: TimelineRow[] = [];
  const links: TimelineLayout["links"] = [];
  let y = AXIS_HEIGHT;
  for (const group of groups) {
    if (group.name) {
      heads.push({ y, id: group.id, name: group.name, count: group.items.length });
      y += GROUP_HEIGHT;
    }
    const inGroup = new Map<string, TimelineRow>();
    for (const item of group.items) {
      const row: TimelineRow = {
        key: `${group.id}:${item.id}`,
        y,
        item,
        bars: item.segments.flatMap((s) => {
          const from = s.from ? x(s.from) : 0;
          const to = s.to ? x(s.to) : width;
          return to > from ? [{ x: from, width: to - from, phase: s.phase, from: s.from, to: s.to }] : [];
        }),
        markers: item.changes
          .filter((change) => change.asset.id === item.id && Date.parse(change.effective_date) >= start && Date.parse(change.effective_date) < start + span)
          .map((change) => ({ x: x(change.effective_date), change })),
      };
      inGroup.set(item.id, row);
      rows.push(row);
      y += ROW_HEIGHT;
    }
    for (const row of inGroup.values()) {
      for (const { x: at, change } of row.markers) {
        for (const successor of change.successors) {
          const target = inGroup.get(successor.id);
          if (!target) continue;
          const down = target.y > row.y ? 1 : -1;
          const from = row.y + ROW_HEIGHT / 2 + 7 * down;
          const to = target.y + ROW_HEIGHT / 2 - 10 * down;
          links.push({ key: `${row.key}>${successor.id}:${change.id}`, path: `M${at} ${from} C${at + 14} ${from}, ${at + 14} ${to}, ${at} ${to}` });
        }
      }
    }
  }
  return { width, height: y + 8, todayX: x(day), ticks, heads, rows, links };
}

/** Diamond around a point, the mark of a planned change. */
export function diamond(x: number, y: number, size = 6): string {
  return `M${x} ${y - size}L${x + size} ${y}L${x} ${y + size}L${x - size} ${y}Z`;
}

export const PHASE_STYLE: Record<LifecyclePhase, { fill: string; stroke: string; text: string; dash?: string }> = {
  Plan: { fill: "var(--surface)", stroke: "var(--info)", text: "var(--info-text)", dash: "4 3" },
  PhaseIn: { fill: "var(--info-soft)", stroke: "var(--info)", text: "var(--info-text)" },
  Active: { fill: "var(--ok-soft)", stroke: "var(--accent-strong)", text: "var(--accent-text)" },
  PhaseOut: { fill: "var(--warn-soft)", stroke: "var(--warn)", text: "var(--warn-text)" },
  EndOfLife: { fill: "var(--neg)", stroke: "var(--neg)", text: "var(--neg-text)" },
};
