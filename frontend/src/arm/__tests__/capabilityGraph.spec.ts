import { describe, expect, it } from "vitest";
import type { CapabilityAnalyticsNodeDTO } from "@/api/client";
import { capabilityGraph } from "@/arm/capabilityGraph";
import { layoutArmDiagram } from "@/arm/layout";

const app = { id: "app", name: "Shop", type: "Application", lifecycle_phase: "Active", attributes: { hosting_model: "Cloud" } };
const capability = (id: string, children: unknown[] = [], apps: unknown[] = []) =>
  ({
    id,
    name: `Capability ${id}`,
    type: "Capability",
    level_name: "Level 1",
    lifecycle_phase: "Active",
    direct_products: [],
    direct_applications: apps,
    rolled_up_app_count: 1,
    children,
  }) as unknown as CapabilityAnalyticsNodeDTO;

describe("capabilityGraph", () => {
  it("shows a shared application once and connects it to every capability", async () => {
    const input = capabilityGraph([capability("a", [capability("b", [], [app])], [app])], (n) => `${n} App`);
    expect(input.nodes.map((n) => n.id)).toEqual(["a", "b", "app"]);
    expect(input.edges.map((e) => e.id).sort()).toEqual(["a-app", "a-b", "b-app"]);

    const layout = await layoutArmDiagram(input);
    expect(layout.nodes.find((n) => n.id === "app")?.data?.lines).toEqual(["Shop", "[Application · Cloud]"]);
    expect(layout.nodes.find((n) => n.id === "a")?.data?.lines).toEqual(["Capability a", "[Level 1 · 1 App]"]);
  });
});
