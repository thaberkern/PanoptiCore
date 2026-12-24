import { describe, expect, it } from "vitest";
import type { PlannedChangeDTO, RoadmapItemDTO } from "@/api/roadmap";
import { addDays, AXIS_HEIGHT, GROUP_HEIGHT, groupItems, layoutTimeline, ROW_HEIGHT } from "@/utils/roadmap";

const asset = (id: string) => ({ id, name: `Asset ${id}`, type: "Application" });
function item(id: string, more: Partial<RoadmapItemDTO> = {}): RoadmapItemDTO {
  return {
    ...asset(id),
    phase: "Active",
    segments: [],
    changes: [],
    deviation: null,
    conflicts: 0,
    domains: [],
    capabilities: [],
    products: [],
    initiatives: [],
    ...more,
  };
}
const replacement = {
  id: "c",
  kind: "replace",
  effective_date: "2027-07-01",
  asset: asset("a"),
  successors: [asset("b")],
} as unknown as PlannedChangeDTO;

describe("roadmap timeline", () => {
  it("adds days across the end of a year", () => {
    expect(addDays("2026-12-31", 1)).toBe("2027-01-01");
  });

  it("shows an item in each of its groups and items without group last", () => {
    const items = [item("a"), item("b", { domains: ["d2", "d1"] })];
    const groups = groupItems(items, "domain", new Map([["d1", "Finance"], ["d2", "Sales"]]), "No domain");
    expect(groups.map((g) => [g.name, g.items.map((i) => i.id)])).toEqual([
      ["Finance", ["b"]],
      ["Sales", ["b"]],
      ["No domain", ["a"]],
    ]);
  });

  it("places bars, markers and the line to the successor", () => {
    const a = item("a", {
      segments: [
        { phase: "Active", from: "", to: "2027-07-01" },
        { phase: "PhaseOut", from: "2050-01-01", to: "" },
      ],
      changes: [replacement],
    });
    // The successor knows the change as well, but only the replaced asset gets the marker.
    const b = item("b", { changes: [replacement] });
    const layout = layoutTimeline([{ id: "d", name: "Finance", items: [a, b] }], "2026-12-24", "quarter");
    const [first, second] = layout.rows;

    expect([first.y, second.y]).toEqual([AXIS_HEIGHT + GROUP_HEIGHT, AXIS_HEIGHT + GROUP_HEIGHT + ROW_HEIGHT]);
    expect(first.bars).toHaveLength(1);
    expect(first.bars[0].x).toBe(0);
    expect(first.markers[0].x).toBeCloseTo(first.bars[0].width);
    expect(second.markers).toEqual([]);
    expect(layout.links).toHaveLength(1);
    expect(layout.todayX).toBeLessThan(first.markers[0].x);
  });
});
