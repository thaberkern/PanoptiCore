import type { CapabilityAnalyticsNodeDTO, ComponentDTO, DiagramEdgeDTO } from "@/api/client";
import type { DiagramInput, LayoutNode } from "@/arm/layout";

/** Capability tree with its products and applications as input for the shared diagram layout. */
export function capabilityGraph(
  roots: CapabilityAnalyticsNodeDTO[],
  appsLabel: (count: number) => string,
): DiagramInput {
  const nodes = new Map<string, LayoutNode>();
  const edges = new Map<string, DiagramEdgeDTO>();

  function addNode(source: CapabilityAnalyticsNodeDTO | ComponentDTO, role: string, subtitle: string) {
    if (nodes.has(source.id)) return;
    nodes.set(source.id, {
      id: source.id,
      entity_id: source.id,
      entity_type: source.type,
      label: source.name,
      role,
      lifecycle_phase: source.lifecycle_phase,
      metadata: {},
      subtitle,
    });
  }

  function connect(source: string, target: string) {
    const id = `${source}-${target}`;
    edges.set(id, { id, relation_id: id, source, target, relation_type: "", label: "", is_cross_domain: false });
  }

  function visit(cap: CapabilityAnalyticsNodeDTO) {
    addNode(cap, "capability", `${cap.level_name} · ${appsLabel(cap.rolled_up_app_count)}`);
    for (const child of cap.children) {
      visit(child);
      connect(cap.id, child.id);
    }
    for (const product of cap.direct_products) {
      addNode(product, "service", product.type);
      connect(cap.id, product.id);
    }
    for (const app of cap.direct_applications) {
      const hosting = app.attributes?.hosting_model;
      addNode(app, "application", hosting ? `${app.type} · ${String(hosting)}` : app.type);
      connect(cap.id, app.id);
    }
  }

  roots.forEach(visit);
  return { scope: "product", nodes: [...nodes.values()], edges: [...edges.values()] };
}
