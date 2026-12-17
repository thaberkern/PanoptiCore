# SPEC-0010: Data-Driven EAM KPIs, Metrics & Target Management

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0004](../adr/0004-native-mcp-server.md)
- **Related Specs:** [Advanced Inventory Filters](./0007-advanced-inventory-filters.md), [Custom Attributes](./0003-custom-attributes.md), [Hierarchical Capability Maps](./0002-hierarchical-capability-maps.md), [Generic Public REST API Standard (`v1`)](./0009-generic-public-rest-api.md)

---

## 1. Purpose

Enable **data-driven Enterprise Architecture Management (EAM)** in PanoptiCore by defining, computing, tracking, and governing **Architecture KPIs and Metrics** directly from live Fact Sheet, relation, subscription, and custom attribute data — complete with **configurable target values, warning/critical thresholds, target dates, scope overrides, historical trends, and actionable drilldowns**.

---

## 2. Standard EAM KPI Catalog (Seeded Defaults)

PanoptiCore ships with a curated set of default KPI definitions (editable and extendable by Admins/Architects):

| Key | Category | Calculation | Default Target | Direction |
| :--- | :--- | :--- | :--- | :--- |
| `cloud_readiness_pct` | Strategy & Modernization | `%` of active Applications with `attr:hosting_model IN ["Cloud", "SaaS"]` | `>= 80%` | `higher_is_better` |
| `eol_risk_pct` | Lifecycle & Risk | `%` of Applications / SoftwareComponents in `lifecycle_phase = EndOfLife` | `<= 0%` | `lower_is_better` |
| `phase_out_ratio_pct` | Lifecycle & Risk | `%` of Applications in `lifecycle_phase = PhaseOut` | `<= 10%` | `lower_is_better` |
| `ownership_coverage_pct` | Governance & Data Quality | `%` of active Fact Sheets with `meta:has_owner = true` | `>= 100%` | `higher_is_better` |
| `required_attributes_pct` | Governance & Data Quality | `%` of active Fact Sheets with `meta:attributes_complete = true` | `>= 95%` | `higher_is_better` |
| `data_freshness_180d_pct` | Governance & Data Quality | `%` of active Fact Sheets updated within 180 days (`meta:updated_within_days <= 180`) | `>= 85%` | `higher_is_better` |
| `orphan_applications_count` | Portfolio Efficiency | Count of Applications without `REALIZES` / `BELONGS_TO` relation | `= 0` | `lower_is_better` |
| `capability_coverage_pct` | Portfolio Efficiency | `%` of leaf Capabilities linked to >= 1 active Product or Application | `>= 95%` | `higher_is_better` |

---

## 3. Declarative Calculation Model

KPIs are stored as **declarative definitions** reusing the `AdvancedFilter` engine (`backend/internal/store/filter_eval.go`) so administrators and architects can create arbitrary KPIs without code changes.

### 3.1 Calculation Types

| `calculation_type` | Formula | Use Case |
| :--- | :--- | :--- |
| `ratio_pct` | `(count(base_filter AND matching_filter) / count(base_filter)) * 100` | Percentages (Cloud Readiness, EoL Risk, Ownership Coverage) |
| `count` | `count(base_filter)` | Absolute counts (Orphan Applications, EoL Systems) |
| `number_agg` | `SUM` / `AVG` / `MIN` / `MAX` of numeric field `agg_field` (`attr:<key>`) across `base_filter` | Cost totals, average technical debt score, risk scores |

### 3.2 Structural Governance Filter Predicates

To express graph- and governance-based KPIs declaratively, `AdvancedFilter` (`FilterRule.Field`) is extended with four built-in `meta:` predicates:

| Field | Supported Operators | Semantics |
| :--- | :--- | :--- |
| `meta:has_owner` | `eq` (`true` / `false`) | `true` if `owner_team_id != null` OR at least one `Responsible` / `Accountable` subscription exists |
| `meta:attributes_complete` | `eq` (`true` / `false`) | `true` if all `is_required = true` custom attributes (direct assignments + attached attribute sets) for the component's `type` / `element_type_id` are non-empty |
| `meta:has_relation` | `eq` / `neq` (`<RELATION_TYPE>`) | `true` if the component has at least one active incoming or outgoing relation of the given type |
| `meta:updated_within_days` | `lte` / `gt` (integer days) | Compares `(now - component.updated_at)` in days |

---

## 4. Target Values, Thresholds & Scopes

### 4.1 Traffic-Light Evaluation (`green` | `yellow` | `red` | `no_data`)

- **Empty Population (`denominator_count == 0` for `ratio_pct` or `number_agg`):**
  - `actual_value = null`, `status = "no_data"` (rendered as a neutral badge; does not trigger false red/green alerts).
- **`higher_is_better`:**
  - `actual >= target_value` → `green`
  - `actual >= warning_threshold` → `yellow`
  - `actual < warning_threshold` (or `<= critical_threshold`) → `red`
- **`lower_is_better`:**
  - `actual <= target_value` → `green`
  - `actual <= warning_threshold` → `yellow`
  - `actual > warning_threshold` (or `>= critical_threshold`) → `red`

### 4.2 Scope Resolution, Governance & Single Active Target

- **Single Active Target per Scope:** Each KPI has exactly one global default target (`scope_type = "global"`, `scope_id = null`) and at most one active target override per `(scope_type, scope_id)` (`capability`, `domain`, or `team`) with `target_value`, `warning_threshold`, optional `critical_threshold`, and optional `target_date`.
- **Centralized Target Governance:** Only principals with role `Architect` or `Admin` may create or modify KPI definitions and target values (`DELETE` of KPI definitions is restricted to `Admin`).
- When evaluating a KPI for a given scope, the most specific matching target override wins; otherwise the global target applies.

### 4.3 Snapshot Automation (Trend History)

- **Internal Go Scheduler + Manual API Trigger:**
  - The Go backend runs a lightweight context-managed background ticker (configured via `KPI_SNAPSHOT_INTERVAL`, default `24h`; set to `0` to disable) that evaluates and persists global snapshots into `kpi_snapshots`.
  - Additionally, `POST /api/v1/kpis/snapshots` allows on-demand or external CI/CronJob snapshot recording (including specific scopes).

### 4.4 Gap-to-Target & Actionable Drilldown

Every evaluation result computes:
- `gap_to_target`: `actual_value - target_value`
- `units_to_target` (for `ratio_pct` & `count`): number of components that must be remediated to reach `target_value`
- Optional `?include=violating_components`: returns the exact list of component IDs/names failing `matching_filter` (for `ratio_pct`) or matching `base_filter` (for `count` with `lower_is_better`).

---

## 5. Data Model (Migration `0007_kpis`)

### 5.1 `kpi_definitions`
| Column | Type | Description |
| :--- | :--- | :--- |
| `id` | `UUID PRIMARY KEY` | Unique KPI ID |
| `key` | `TEXT UNIQUE NOT NULL` | Stable machine key (e.g. `cloud_readiness_pct`) |
| `name` | `TEXT NOT NULL` | Display name |
| `description` | `TEXT NOT NULL DEFAULT ''` | Business rationale & formula explanation |
| `category` | `TEXT NOT NULL` | `strategy` \| `lifecycle` \| `portfolio` \| `governance` \| `arm` \| `custom` |
| `calculation_type` | `TEXT NOT NULL` | `ratio_pct` \| `count` \| `number_agg` |
| `agg_operator` | `TEXT NULL` | `sum` \| `avg` \| `min` \| `max` (for `number_agg`) |
| `agg_field` | `TEXT NULL` | e.g. `attr:annual_cost` (for `number_agg`) |
| `unit` | `TEXT NOT NULL` | `percent` \| `count` \| `currency` \| `score` |
| `direction` | `TEXT NOT NULL` | `higher_is_better` \| `lower_is_better` |
| `base_filter` | `JSONB NOT NULL` | `AdvancedFilter` defining denominator / population |
| `matching_filter` | `JSONB NULL` | `AdvancedFilter` defining numerator (for `ratio_pct`) |
| `version` | `BIGINT NOT NULL DEFAULT 1` | Optimistic locking version (`ETag`/`If-Match`) |
| `created_at` / `updated_at` | `TIMESTAMPTZ NOT NULL` | Audit timestamps |

### 5.2 `kpi_targets`
| Column | Type | Description |
| :--- | :--- | :--- |
| `id` | `UUID PRIMARY KEY` | Target ID |
| `kpi_id` | `UUID NOT NULL REFERENCES kpi_definitions(id) ON DELETE CASCADE` | Parent KPI |
| `scope_type` | `TEXT NOT NULL` | `global` \| `capability` \| `domain` \| `team` |
| `scope_id` | `UUID NULL` | Nullable for `global`; references scoped `components(id)` otherwise |
| `target_value` | `DOUBLE PRECISION NOT NULL` | Goal value |
| `warning_threshold` | `DOUBLE PRECISION NOT NULL` | Yellow threshold |
| `critical_threshold` | `DOUBLE PRECISION NULL` | Optional explicit red threshold |
| `target_date` | `DATE NULL` | Optional milestone date (e.g. `2027-06-30`) |
| `UNIQUE (kpi_id, scope_type, COALESCE(scope_id, '00000000-0000-0000-0000-000000000000'))` | | One target per KPI and scope |

### 5.3 `kpi_snapshots`
| Column | Type | Description |
| :--- | :--- | :--- |
| `id` | `UUID PRIMARY KEY` | Snapshot ID |
| `kpi_id` | `UUID NOT NULL REFERENCES kpi_definitions(id) ON DELETE CASCADE` | KPI reference |
| `scope_type` | `TEXT NOT NULL` | `global` \| `capability` \| `domain` \| `team` |
| `scope_id` | `UUID NULL` | Scoped entity ID |
| `actual_value` | `DOUBLE PRECISION NULL` | Measured value (`NULL` when status is `no_data`) |
| `target_value` | `DOUBLE PRECISION NOT NULL` | Target value at snapshot time |
| `status` | `TEXT NOT NULL` | `green` \| `yellow` \| `red` \| `no_data` |
| `numerator_count` | `INTEGER NOT NULL DEFAULT 0` | Numerator count |
| `denominator_count` | `INTEGER NOT NULL DEFAULT 0` | Denominator count |
| `recorded_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | Snapshot timestamp |

---

## 6. REST API (`/api/v1`) & Native MCP Integration

All endpoints strictly conform to [`spec/0009-generic-public-rest-api.md`](./0009-generic-public-rest-api.md) (OpenAPI 3.1 contract-first, uniform `{ items, total, limit, offset }` pagination, `ETag`/`If-Match`, RFC 9457 `application/problem+json` errors, RBAC & PAT support).

### 6.1 REST Endpoints

- **KPI Definitions & Targets:**
  - `GET /api/v1/kpis` (Read: `Viewer+`) — Paginated list of KPI definitions (with `?include=targets`).
  - `POST /api/v1/kpis` (Write: `Architect`, `Admin`) — Create KPI definition + default target.
  - `GET /api/v1/kpis/{id}` (Read: `Viewer+`) — Canonical KPI definition (`?include=targets`).
  - `PUT / PATCH /api/v1/kpis/{id}` (Write: `Architect`, `Admin`) — Full or partial update (`If-Match`).
  - `DELETE /api/v1/kpis/{id}` (Write: `Admin`) — Delete KPI definition.
  - `PUT /api/v1/kpis/{id}/targets` (Write: `Architect`, `Admin`) — Upsert global or scoped target values.
  - `DELETE /api/v1/kpis/{id}/targets/{targetId}` (Write: `Architect`, `Admin`) — Remove a scoped target override.
- **Evaluation & Historical Snapshots:**
  - `GET /api/v1/kpis/evaluate?scope_type=global|capability|domain|team&scope_id=...&include=violating_components` (Read: `Viewer+`) — Live evaluation of all (or filtered `?category=`) KPIs with `actual_value`, `target_value`, `status`, `gap_to_target`, `units_to_target`, and trend delta vs. latest snapshot.
  - `GET /api/v1/kpis/{id}/landscape?entry_type=capability|domain&parent_id=...` (Read: `Viewer+`) — Hierarchical system-landscape KPI heatmap evaluation. Returns breadcrumbs (root to `parent_id`) and the child landscape tiles (`Capability L1..LX` / `Domain` → `Product` → `Application` → `SoftwareComponent` → `MicroComponent`) colored by KPI target compliance (`green` | `yellow` | `red` | `no_data`) computed over each node's subtree.
  - `POST /api/v1/kpis/snapshots` (Write: `Architect`, `Admin`, or M2M PAT cron job) — Record current evaluation snapshots for trend tracking.
  - `GET /api/v1/kpis/{id}/snapshots?scope_type=global&scope_id=...&limit=50&offset=0` (Read: `Viewer+`) — Paginated historical trend series.

### 6.2 Native MCP Tools (`/mcp`)

- `evaluate_kpis(scope_type?, scope_id?, category?, include_violations?)` — Returns live KPI scorecard, target gaps, and violating components so AI agents can pinpoint architecture compliance issues and propose remediation plans.
- `get_kpi_trend(kpi_key, scope_type?, scope_id?, limit?)` — Returns historical snapshot series for a KPI.

---

## 7. Frontend UX (Onyx UI)

1. **Dashboard & Executive KPI Scorecard (Topic-Grouped Compact Rows & Heatmap):**
   - **Interactive Status Filter Pills:** The header compliance pills (`✓ On Target`, `⚠ Warning`, `✗ Off Target`, `— No Data`) act as clickable toggle quick-filters (`activeStatusFilter`). Clicking a pill filters both the *Rows* and *Heatmap* views to KPIs matching that status (hiding empty topics); clicking the active pill again clears the filter.
   - **View Switcher (`Rows` | `Heatmap`):**
     - **Compact Rows View:** KPIs are grouped by Topic (`category`) into a responsive 2-column grid of Topic `OnyxCard`s. Each Topic header shows its title and compact status summary (`✓ / ⚠ / ✗`), and each KPI renders as a single compact row (status dot, title + population subline, inline progress bar with `target_value` marker, actual/target/trend readout, inline violation toggle, and 1-click jump to `InventoryView`).
     - **Landscape KPI Heatmap View with Bidirectional Drilldown & Rollup:** Renders the **system landscape itself** as color-coded heatmap tiles evaluated against a user-selected KPI and its target value (`green` / `yellow` / `red` / `no_data`).
       - Supports two entry hierarchies matching `SPEC-0002`:
         - **Capabilities:** `Capability L1` → `Capability L2..Lx` → `Product` → `Application` → `SoftwareComponent` → `MicroComponent`
         - **Domains:** `Domain` → `Product` (or `Team`) → `Application` → `SoftwareComponent` → `MicroComponent`
       - Clicking a landscape tile with children (`child_count > 0`) drills one level deeper; a clickable **Breadcrumb bar** and **`↑ Level Up`** button allow ascending to any higher level at any time.
       - The header status pills (`✓ On Target`, `⚠ Warning`, `✗ Off Target`, `— No Data`) filter the currently displayed landscape tiles by their KPI target compliance, and each tile provides a direct Fact Sheet link (`↗`).
   - Scope switcher (`Global` | `Domain` | `Capability` | `Team`) and topic filter.
2. **Admin / Architect KPI & Target Management (`/admin` → Tab *KPIs & Targets*):**
   - Visual form reusing `<AdvancedFilterBar>` rule builders for `base_filter` and `matching_filter`, plus a target override table per `scope_type` / `scope_id`.
3. **Capability Map KPI Overlay:**
   - Optional heatmap mode coloring capabilities by traffic-light compliance (`green` / `yellow` / `red`) for any selected KPI.
