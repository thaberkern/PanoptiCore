# SPEC-0002: Hierarchical Capability Maps, Heatmaps & Responsibility Views

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0004](../adr/0004-native-mcp-server.md), [ADR-0005](../adr/0005-graph-visualization-vue-flow.md)
- **Related Specs:** [ARM Diagram Auto-Generation](./0001-arm-diagram-auto-generation.md)
- **Reference:** Schwarz Capability-Based Planning (`https://principles.schwarz/capability-spec/`)

---

## 1. Purpose

Enable multi-level, configurable **Business Capability Maps** with drilldown across all hierarchy levels, multiple list and graphical representations for relationship discovery, dynamic **Heatmap** analytics (e.g., *Cloud vs. OnPrem* readiness), and stakeholder responsibility views (*"My Capabilities"*).

---

## 2. Configurable Capability Hierarchy Levels (Global)

### 2.1 Level Registry (`capability_levels` table)
- Global scheme across PanoptiCore (one canonical corporate Capability Map).
- Columns:
  - `level_number` (`INT PRIMARY KEY`, `1..N`)
  - `name` (`TEXT NOT NULL`, default: `"Level 1"`, `"Level 2"`, …)
  - `description` (`TEXT NOT NULL DEFAULT ''`)
  - `color_token` (`TEXT`, optional Onyx color token for visual level differentiation)
  - `created_at`, `updated_at`
- **Admin UI (`/admin/capability-levels`):**
  - Admins (`RoleAdmin`) can add arbitrary new levels (`Level 1..X`), rename levels individually (e.g., `L1: Value Stream`, `L2: Capability Domain`, `L3: Business Capability`, `L4: Business Function`), reorder descriptions/colors, and delete unused levels (blocked if any `Capability` is assigned to that level).

### 2.2 Strict `N-1` Tree Invariant
- Every `Capability` stores its `level_number` (in `attributes.level_number` or dedicated column `capability_level_number`).
- **Rule:**
  - `Level 1` Capabilities MUST have `parent_id IS NULL`.
  - Any `Level N` Capability (`N > 1`) MUST have a `parent_id` pointing to an existing `Capability` at `Level N - 1`.
- This invariant guarantees deterministic bottom-up metric rollups and clean top-down drilldown at every level.

---

## 3. End-to-End Architecture Chain (Meta-Model Extension `0002`)

To support full traceability from strategic Capabilities down to independently deployable MicroComponents, Migration `0002` extends the canonical meta-model with `Product` and `SoftwareComponent`:

```text
Capability (Level 1)
  └─ Capability (Level 2)
       └─ ... Capability (Level X)
            └─ Product                (SUPPORTS_CAPABILITY)
                 └─ Application       (CONTAINS_APPLICATION)
                      └─ SoftwareComponent   (CONTAINS_COMPONENT)
                           └─ MicroComponent (CONTAINS_MICROCOMPONENT)
```

### 3.1 New `meta_types`
| Key | Label | Layer | Description |
| :--- | :--- | :--- | :--- |
| `Product` | Product | Business | Business/IT product realizing one or more Capabilities and grouping Applications |
| `SoftwareComponent` | Component | Application | Logical software module inside an Application |

*(Existing types `Capability`, `BusinessFunction`, `Application`, `Service`, `MicroComponent`, `ITComponent`, `DataObject` remain fully supported.)*

### 3.2 Extended `meta_relation_types`
| Key | Direction | Description |
| :--- | :--- | :--- |
| `PART_OF_CAPABILITY` | `Capability (Level N) -> Capability (Level N-1)` | Strict `N-1` Capability hierarchy |
| `SUPPORTS_CAPABILITY` | `Product -> Capability` | Product supporting a Capability at any Level |
| `CONTAINS_APPLICATION` | `Product -> Application` | Product grouping one or more Applications |
| `CONTAINS_COMPONENT` | `Application -> SoftwareComponent` *(or `MicroComponent`)* | Application broken down into logical Components |
| `CONTAINS_MICROCOMPONENT` | `SoftwareComponent -> MicroComponent` | Component broken down into deployable MicroComponents |

*(Existing ARM relations `IMPLEMENTS_SERVICE` and `REALIZES_FUNCTION` remain valid; rollups aggregate Applications linked either via `Product -> Application` or directly via `Service/Application -> REALIZES_FUNCTION`.)*

---

## 4. Representations & Drilldown UX

All four views share the same **Breadcrumb Drilldown Bar** (`All > L1 > L2 > ...`), global search, level depth selector, and heatmap dimension selector:

1. **Hierarchical List & Tree View (`OnyxTable` + expandable tree):**
   - Fast full-text search, sorting, inline filtering, and direct links to Fact Sheets.
   - Displays per row: Capability Name, Level Badge (`OnyxTag`), Responsible/Accountable Owner, Direct + Rolled-up Product/Application counts, and Heatmap breakdown bar (e.g., `75% Cloud · 25% OnPrem`).
2. **Nested Box Map (LeanIX-style Capability Matrix):**
   - Nested boxes (`Level N` containing `Level N+1` boxes) with configurable display depth (default: 2 levels below the current drilldown root).
   - Box background/border tinted by the active Heatmap dimension; clicking any box drills down into that subtree.
3. **Treemap / TreeChart Heatmap (Proportional Area View):**
   - Designed for dynamic stakeholder questions (e.g., *"As owner of a Level 2 Capability, which Products and Applications across my sub-capabilities are already in the Cloud vs. still OnPrem?"*).
   - Tile area proportional to rolled-up Application/Product count; color reflects dominant category or Cloud-readiness ratio (e.g., Green = 100% Cloud/SaaS, Amber = Hybrid/Mixed, Red = OnPrem, Neutral = Unmapped).
   - Hover tooltip shows exact counts & percentages; clicking a tile drills down or opens the filtered Application list.
4. **Vue Flow Hierarchy Graph (Relationship & Traceability Explorer):**
   - Interactive **Vue Flow + `elkjs`** graph tracing `Capability (L1..LX) -> Product -> Application -> SoftwareComponent -> MicroComponent` (and optionally `Service`, `DataObject`, `Platform`).
   - Optimized for exploring cross-cutting dependencies and shared Applications supporting multiple Capabilities.

---

## 5. Dynamic Heatmap & Rollup Engine

### 5.1 Hosting / Cloud-Readiness Resolution (`hosting_model`)
For each `Application` (and optionally `MicroComponent`), `hosting_model` resolves in priority order:
1. Explicit `attributes.hosting_model` on the `Application` (`Cloud` | `SaaS` | `Hybrid` | `OnPrem`).
2. **Automatic Fallback via `RUNS_ON`:** If unset on the `Application`, inspect linked `Platform` / `ITComponent` nodes via `RUNS_ON` and derive `hosting_model` from the platform's `attributes.hosting_model` (e.g., `STACKIT Cloud Foundry` → `Cloud`).
3. Otherwise `"Unknown"`.

### 5.2 Backend Analytics Endpoint & MCP Tool
- **REST:** `GET /api/v1/capabilities/analytics`
  - Query params:
    - `root_id` (optional UUID — scopes the tree to a specific Capability for drilldown)
    - `max_depth` (optional integer — limits returned subtree depth)
    - `metric`: `hosting_model` | `lifecycle` | `sourcing` | `app_count` (default `hosting_model`)
    - `owner_user_id` (optional — filters to Capabilities where the user holds a Subscription)
  - Returns hierarchical tree with per-node `direct_products`, `direct_applications`, deduplicated `rolled_up_applications`, and `metric_breakdown` (`map[string]int` + percentage scores).
- **MCP Tool:** `query_capability_heatmap(root_id, metric, owner_user_id)` returning the same analytics payload for AI agents.

---

## 6. Future Step: Responsibilities & Owner Cockpit

### 6.1 Generic Fact Sheet Subscriptions (`subscriptions` table)
- Reusable across all Fact Sheets and global Capability Levels:
  - `id` (`UUID PRIMARY KEY`)
  - `component_id` (`UUID NULL REFERENCES components(id)`)
  - `capability_level_number` (`INT NULL REFERENCES capability_levels(level_number)`)
  - `user_id` (`UUID NULL REFERENCES users(id)`) / `external_subject` (`TEXT`, OIDC-ready)
  - `role` (`TEXT NOT NULL`: `Responsible` | `Accountable` | `Observer`)
  - `created_at`

### 6.2 Owner Cockpit ("My Responsibility Area")
- Dedicated filter toggle **"My Capabilities"** in the Capability Map UI that automatically scopes the tree to all Capabilities (and their full subtrees) where the signed-in user is `Responsible` or `Accountable`.
- One-click dynamic question presets rendered directly in the **Treemap / TreeChart Heatmap**:
  - *Cloud vs. OnPrem Readiness* (`metric=hosting_model`)
  - *Lifecycle / End-of-Life Risk* (`metric=lifecycle`)
  - *Make / Buy / Use Sourcing Mix* (`metric=sourcing`)
  - *Application Redundancy / Overlap* (`metric=app_count`)
