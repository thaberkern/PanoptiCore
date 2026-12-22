# SPEC-0001: Automatic ARM Diagram Generation (Domains & Products)

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0004](../adr/0004-native-mcp-server.md), [ADR-0005](../adr/0005-graph-visualization-vue-flow.md)
- **Reference:** Schwarz Architecture Runtime Model (`https://principles.schwarz/arm-spec/`)

---

## 1. Purpose

Automatically generate up-to-date **Architecture Runtime Model (ARM)** diagrams directly from PanoptiCore's Fact Sheet & Relation graph for two flight levels:

| Scope | Root Entity | Flight Level | Purpose |
| :--- | :--- | :--- | :--- |
| **Product / Application ARM** | `Application` | Operational | Black-box Macro Architecture of one application: owning `Team`, exposed `Services` (`UI`/`API`/`EVENT`), owned `DataObjects`, realized `Capabilities`/`BusinessFunctions`, 1-hop upstream/downstream `Dependencies`, and `Platform` (`RUNS_ON`). |
| **Domain ARM** | `Domain` | Scaled | Landscape view of all `Teams` and `Applications` inside a Domain, intra-domain vs. cross-domain `Dependencies`, shared `Platforms`, and Domain `Capabilities`. |

---

## 2. Backend Extraction Contract

### 2.1 REST Endpoint & MCP Tool
- **REST:** `GET /api/v1/arm/diagrams/generate`
  - Query parameters:
    - `scope`: `product` | `domain` (required)
    - `root_id`: UUID of the root `Application` or `Domain` (required)
    - `depth`: integer `1..3` (default `1`)
    - `show_data`: boolean (default `true`)
    - `show_capabilities`: boolean (default `true`)
    - `show_platforms`: boolean (default `true`)
    - `group_by`: `team` | `capability` (for `scope=domain`, default `team`)
- **MCP Tool:** `generate_arm_diagram(scope, root_id, options)` returns the same `AutoDiagramDTO`.

### 2.2 Graph Extraction Rules
1. **Product Scope (`root_id = ApplicationID`):**
   - Load root `Application` + `Team` (`OWNS_APP`) + `Domain` (`BELONGS_TO_DOMAIN`).
   - Load exposed `Services` (`IMPLEMENTS_SERVICE`).
   - Load owned `DataObjects` (`OWNS_DATA`) if `show_data=true`.
   - Load realized `BusinessFunctions` / `Capabilities` (`REALIZES_FUNCTION` or direct shortcut) if `show_capabilities=true`.
   - Load **Downstream** dependencies (`CONSUMES_SERVICE` -> target `Service` + owning `Application`; or `DEPENDS_ON_APP`).
   - Load **Upstream** consumers (other `Applications` consuming any of the root's `Services`, or `DEPENDS_ON_APP` targeting root).
   - Load `Platform` (`RUNS_ON`) if `show_platforms=true`, **excluding** the platform's own internal dependencies (e.g., SIAM) per the Schwarz ARM Platform rule.

2. **Domain Scope (`root_id = DomainID`):**
   - Load all `Teams` in the `Domain` (`BELONGS_TO_DOMAIN`) and all `Applications` they own (`OWNS_APP`).
   - Load `Services` for those Applications participating in dependencies (or all when toggled).
   - Partition dependency edges into:
     - **Intra-domain edges** (`is_cross_domain: false`): both endpoints inside the Domain.
     - **Cross-domain edges** (`is_cross_domain: true`): one endpoint outside the Domain; external Applications are rendered outside the Domain boundary with their owning Domain badge.

### 2.3 Response DTO (`AutoDiagramDTO`)
```json
{
  "scope": "product",
  "root_id": "uuid",
  "generated_at": "2026-12-16T10:00:00Z",
  "nodes": [
    {
      "id": "node-uuid",
      "entity_id": "uuid",
      "entity_type": "Application",
      "label": "Article Service",
      "parent_node_id": "team-node-uuid",
      "lifecycle_phase": "Active",
      "sourcing": "MAKE",
      "metadata": {
        "team_name": "Core Catalog",
        "domain_name": "Merchandising",
        "service_type": "API",
        "version": 4
      }
    }
  ],
  "edges": [
    {
      "id": "edge-uuid",
      "relation_id": "uuid",
      "source": "node-uuid-1",
      "target": "node-uuid-2",
      "relation_type": "CONSUMES_SERVICE",
      "label": "REST / JSON",
      "is_cross_domain": false
    }
  ],
  "source_versions": {
    "uuid": 4
  }
}
```

---

## 3. Deterministic Auto-Layout (Vue Flow + `elkjs`)

### 3.1 Product ARM Layout (Left-to-Right Flow)
1. **Top Band:** Realized `Capabilities` / `BusinessFunctions`.
2. **Left Column:** Upstream consuming `Applications`.
3. **Center Focus Box:** Root `Application` (Team + Lifecycle + Sourcing badges), with exposed `Services` docked along its edges and owned `DataObjects` grouped beneath it.
4. **Right Column:** Downstream consumed `Services` grouped inside their owning `Applications`.
5. **Bottom Reference Box:** `Platform` (`RUNS_ON`, e.g., SAP SID, Mendix STACKIT, ServiceNow) styled as a dashed reference container.

### 3.2 Domain ARM Layout (Compound Grouping)
1. **Outer Container:** `Domain` boundary node.
2. **Inner Containers:** Grouped by `Team` (or `Capability` via `group_by`), containing each `Application` node.
3. **External Perimeter:** External `Applications` (tagged with their Domain) connected via highlighted cross-domain edges.

### 3.3 Edges & Labels
- ELK routes edges at right angles around nodes and reserves space for their labels. Relations between a container and its own content are shown by nesting only.
- After a node is moved, its edges connect the facing sides directly (`frontend/src/arm/geometry.ts`). Display and SVG export share the same routes.

---

## 4. Live vs. Pinned ("Saved") Mode & Export

- **Live Mode (Default):** Generated on the fly from PostgreSQL; always 100% consistent with Fact Sheets.
- **Pinned Mode (`diagrams` table):**
  - Persists `scope`, `root_id`, `filters`, and `positions` (`entity_id -> { x, y, width, height }`).
  - On load, PanoptiCore re-runs live extraction and merges pinned coordinates by `entity_id`:
    - Existing nodes keep saved coordinates while updating labels, owners, and lifecycle badges live.
    - Newly added dependencies/services are auto-placed near their parent and visually flagged as new.
    - Removed entities are automatically dropped with a non-blocking diff banner.
- **Export:** One-click SVG and PNG export stamped with generation timestamp, source versions, and PanoptiCore deep-link URL.
