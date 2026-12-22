import { describe, expect, it } from "vitest";
import type { ChartNodeDTO, EmployeeDTO } from "@/api/organization";
import { intersects, routeEdges } from "@/arm/geometry";
import { type ChartLine, initialExpanded, keepInPlace, layoutOrgChart, visibleRows } from "@/organization/chartLayout";
import { countryName, locationLabel } from "@/organization/countries";
import { decodeCsv, employeesToCsv } from "@/organization/csv";

function person(id: string, parent?: string): ChartNodeDTO {
  return { id, parent_id: parent, kind: "employee", entity_id: id, name: `Person ${id}`, matches: true, people_below: 0 };
}
const describeNode = (node: ChartNodeDTO): ChartLine[] => [{ text: node.name, tone: "title" }];

/** Two branches with 30 and 3 people, one person without reports in between. */
function sample(): ChartNodeDTO[] {
  return [
    person("top"),
    person("a", "top"),
    ...Array.from({ length: 30 }, (_, i) => person(`a${i}`, "a")),
    person("b", "top"),
    person("c", "top"),
    ...Array.from({ length: 3 }, (_, i) => person(`c${i}`, "c")),
    person("c00", "c0"),
  ];
}

describe("organization chart layout", () => {
  it("places visible nodes without overlaps and connects each one to its parent", () => {
    const nodes = sample();
    const layout = layoutOrgChart(nodes, new Set(["top", "a", "c", "c0"]), describeNode);
    expect(layout.nodes).toHaveLength(nodes.length);
    expect(layout.edges).toHaveLength(nodes.length - 1);

    const boxes = layout.nodes.map((n) => {
      const style = n.style as Record<string, string>;
      return { id: n.id, ...n.position, width: parseFloat(style.width), height: parseFloat(style.height) };
    });
    boxes.forEach((a, i) => boxes.slice(i + 1).forEach((b) => expect(intersects(a, b), `${a.id} and ${b.id}`).toBe(false)));

    // The planned routes are used as they are and do not cross any node.
    const routes = routeEdges(boxes, layout.edges.map((e) => ({ ...e, labelWidth: 0, planned: e.data?.planned })));
    for (const edge of layout.edges) {
      const points = routes.get(edge.id)!.points;
      expect(points).toEqual(edge.data!.planned!.points);
      for (let i = 1; i < points.length; i++) {
        const [from, to] = [points[i - 1], points[i]];
        const line = {
          x: Math.min(from.x, to.x),
          y: Math.min(from.y, to.y),
          width: Math.abs(from.x - to.x),
          height: Math.abs(from.y - to.y),
        };
        for (const box of boxes) {
          if (box.id !== edge.source && box.id !== edge.target) expect(intersects(line, box), `${edge.id} crosses ${box.id}`).toBe(false);
        }
      }
    }
  });

  it("opens the first levels, but not very large groups", () => {
    expect([...initialExpanded(sample(), false)].sort()).toEqual(["a", "c", "top"]);
    const crowd = [person("g"), ...Array.from({ length: 41 }, (_, i) => person(`g${i}`, "g"))];
    expect(initialExpanded(crowd, false).size).toBe(0);
    expect(initialExpanded(crowd, true).has("g")).toBe(true);
  });

  it("keeps the toggled node in place", () => {
    const open = layoutOrgChart(sample(), new Set(["top", "a", "c"]), describeNode);
    const before = open.nodes.find((n) => n.id === "c")!.position;
    const closed = keepInPlace(layoutOrgChart(sample(), new Set(["top", "c"]), describeNode), "c", before);
    expect(closed.nodes.find((n) => n.id === "c")!.position).toEqual(before);
  });

  it("lists visible rows with their level", () => {
    const rows = visibleRows(sample(), new Set(["top"]));
    expect(rows.map((r) => [r.node.id, r.level])).toEqual([["top", 0], ["a", 1], ["b", 1], ["c", 1]]);
  });

  it("handles 2,000 people quickly", () => {
    const nodes = Array.from({ length: 2000 }, (_, i) => person(String(i), i ? String(Math.floor((i - 1) / 8)) : undefined));
    const start = performance.now();
    const layout = layoutOrgChart(nodes, new Set(nodes.map((n) => n.id)), describeNode);
    expect(layout.nodes).toHaveLength(2000);
    expect(performance.now() - start).toBeLessThan(1000);
  });
});

describe("employee csv", () => {
  const employee = (id: string, more: Partial<EmployeeDTO> = {}): EmployeeDTO => ({
    id,
    name: `Name ${id}`,
    email: `${id}@example.org`,
    tags: [],
    teams: [],
    leads: [],
    version: 1,
    ...more,
  });

  it("exports names, escapes formulas and uses the ID for ambiguous teams", () => {
    const boss = employee("boss");
    const e = employee("e", {
      name: "=cmd",
      manager_id: "boss",
      tags: [{ id: "1", name: "X" }, { id: "2", name: "Y" }],
      teams: [{ id: "t1", name: "Alpha", is_home: true }, { id: "t2", name: "Beta", is_home: false }],
    });
    const teams = [{ id: "t1", name: "Alpha" }, { id: "t2", name: "Beta" }, { id: "t3", name: "beta " }];
    const [header, row] = employeesToCsv([e], [e, boss], teams).split("\r\n");
    expect(header).toBe("email;name;external_id;location;role;tags;home_team;teams;manager_email");
    expect(row).toBe(`"e@example.org";"'=cmd";;;;"X|Y";"Alpha";"Alpha|t2";"boss@example.org"`);
  });

  it("reads UTF-8 and Windows encoding", () => {
    expect(decodeCsv(new TextEncoder().encode("Jörg").buffer as ArrayBuffer)).toBe("Jörg");
    expect(decodeCsv(new Uint8Array([0x4a, 0xf6, 0x72, 0x67]).buffer)).toBe("Jörg");
  });
});

describe("countries", () => {
  it("uses the language of the app", () => {
    expect(countryName("DE", "de-DE")).toBe("Deutschland");
    expect(locationLabel({ name: "Berlin", city: "Berlin", country_code: "DE" }, "en-US")).toBe("Berlin, Germany");
    expect(locationLabel({ name: "HQ", city: "Ulm", country_code: "DE" }, "en-US")).toBe("HQ, Ulm, Germany");
  });
});
