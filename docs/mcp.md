# PanoptiCore — Native MCP Server Documentation

PanoptiCore exposes a **native Model Context Protocol (MCP) server** directly from the Go backend so AI coding assistants (OpenCode, Claude Code), enterprise copilots, and automation workflows can query, analyze, and—when authorized—update Enterprise Architecture & Schwarz ARM data.

---

## 1. Endpoint, Transport & Authentication

| Property | Value |
| :--- | :--- |
| **Endpoint** | `POST /mcp` (JSON-RPC 2.0) & `GET /mcp` (discovery metadata) |
| **Transport** | Streamable HTTP (`application/json`, JSON-RPC 2.0) |
| **Protocol Version** | `2025-03-26` |
| **Server Name** | `panopticore-mcp` |
| **Authentication** | `Authorization: Bearer <JWT>` (reuses `internal/auth.Authenticator`) |

### Authentication & RBAC
Every MCP request goes through the exact same authentication and RBAC pipeline as `/api/v1`:
- **Phase 1 (Local Auth):** Obtain a Bearer JWT via `POST /api/v1/auth/login`.
- **Phase 2 (Company IdP / SIAM):** Pass the OIDC access token directly as `Authorization: Bearer <token>`.
- **Role Enforcement:**
  - `Viewer`: Can read all MCP Resources and call all read and analytics Tools.
  - `Contributor`, `Architect`, `Admin`: Can additionally invoke write Tools (`upsert_component`, `create_relation`). Every write creates an immutable snapshot in `component_versions` / `relation_versions` attributed to the authenticated user's email.

---

## 2. Available MCP Resources

### Static Resources (`resources/list`)

| URI | Description | Data Returned |
| :--- | :--- | :--- |
| `eam://metamodel` | Complete PanoptiCore Meta-Model | `types`, `relation_types`, `capability_levels`, `element_types`, `attributes` (incl. `options` & `is_required`), and `attribute_sets`. |
| `eam://capabilities/map` | Full Business Capability Map & Cloud Heatmap | Hierarchical Capability tree (`L1..LX`) with rolled-up Applications, `cloud_readiness_pct`, `metric_breakdown`, and owner `subscriptions`. |

### Parameterized URI Templates (`resources/templates/list`)

| URI Template | Description | Data Returned |
| :--- | :--- | :--- |
| `eam://components/{id}` | Single Fact Sheet | `component` (metadata, `element_type_id`, custom `attributes`, `version`), `relations[]`, and `subscriptions[]` (Responsible/Accountable/Observer). |
| `eam://arm/product/{id}` | Product / Application ARM | Schwarz ARM Macro Architecture graph (`AutoDiagramDTO`: root Application, exposed Services, owned DataObjects, realized Capabilities, upstream/downstream Dependencies, and Platform `RUNS_ON` without duplicating platform-internal dependencies). |
| `eam://arm/domain/{id}` | Domain ARM Landscape | Schwarz ARM Domain graph (`AutoDiagramDTO`: Domain → Teams → Applications, intra-domain vs. cross-domain dependencies, external Domain badges, and shared Platforms). |

---

## 3. Available MCP Tools (`tools/list`)

### Read & Analytics Tools (All Authenticated Roles)

#### 1. `search_components`
Search and filter Fact Sheets across the entire EAM inventory.
- **Arguments:**
  - `query` *(string, optional)* — Full-text search across name, description, and type
  - `type` *(string, optional)* — Meta-type key (`Capability`, `Product`, `Application`, `Service`, `SoftwareComponent`, `MicroComponent`, `DataObject`, `Domain`, `Team`, `ITComponent`)
  - `lifecycle_phase` *(string, optional)* — `Plan` | `PhaseIn` | `Active` | `PhaseOut` | `EndOfLife`
  - `tag` *(string, optional)* — Exact tag filter
  - `limit` *(integer, optional, 1..200)*

#### 1b. `query_components`
Run an advanced boolean (`AND` / `OR`) filter query across fixed Fact Sheet fields (`type`, `element_type_id`, `name`, `description`, `lifecycle_phase`, `tags`, `version`) and any custom attribute (`attr:<key>`).
- **Arguments:**
  - `query` *(string, optional)* — Optional full-text search
  - `combinator` *(string, `"AND"` | `"OR"`, default `"AND"`)*
  - `rules` *(array of `{ field, operator, value? }`)* — Operators: `eq`, `neq`, `in`, `not_in`, `contains`, `not_contains`, `gt`, `gte`, `lt`, `lte`, `is_empty`, `is_not_empty`. Also supports `bom:package`, `bom:name`, `bom:vendor`, `bom:license`.
  - `limit` / `offset` *(integer, optional)*

#### 1c. `search_bom`
Find `Application`, `Product`, `SoftwareComponent`, or `MicroComponent` Fact Sheets using a specific framework/library and SemVer version (rolling up child component BOMs automatically).
- **Arguments:**
  - `name` *(string, required)* — Framework or library name (e.g. `spring-boot`, `pgx`, `log4j-core`)
  - `version_op` *(string, `"eq"|"neq"|"prefix"|"lt"|"lte"|"gt"|"gte"`, default `"eq"`)*
  - `version` *(string, optional)* — Exact version or SemVer bound (e.g. `1.5.19`)
  - `vendor` *(string, optional)* — Manufacturer / publisher filter
  - `component_type` *(string, optional)* — Restrict to a specific meta-type (e.g. `Application`)
  - `limit` *(integer, optional)*

#### 2. `get_arm_context`
Retrieve the complete Schwarz ARM Macro Architecture context for one Application in a single call.
- **Arguments:**
  - `application_id` *(string, required)* — UUID of the Application Fact Sheet
  - `at` *(string, date, optional)* — Landscape at a future day instead of today

#### 3. `generate_arm_diagram`
Generate an automatic ARM Diagram graph (`nodes`, `edges`, `source_versions`) for either Operational (`product`) or Scaled (`domain`) flight levels.
- **Arguments:**
  - `scope` *(string, required)* — `"product"` | `"domain"`
  - `root_id` *(string, required)* — UUID of the root Application or Domain
  - `show_data` *(boolean, default `true`)*
  - `show_capabilities` *(boolean, default `true`)*
  - `show_platforms` *(boolean, default `true`)*
  - `at` *(string, date, optional)* — Landscape at a future day instead of today

#### 4. `query_capability_heatmap`
Run dynamic hierarchical Capability Map rollups & Heatmap queries (e.g., *"Which applications under my Level 2 Capability are already in the Cloud vs. OnPrem?"*).
- **Arguments:**
  - `root_id` *(string, optional)* — Drill down into a specific Capability UUID
  - `metric` *(string, optional, default `"hosting_model"`)* — `"hosting_model"` (uses Application attribute + `RUNS_ON` platform fallback), `"lifecycle"`, `"sourcing"`, `"business_criticality"`, or any heatmap-eligible custom attribute key
  - `max_depth` *(integer, optional)* — Limit subtree depth
  - `mine` *(boolean, optional)* — When `true`, scopes results to Capabilities where the authenticated user is `Responsible` or `Accountable`
  - `at` *(string, date, optional)* — Landscape at a future day instead of today

#### 5. `get_impact_analysis`
Compute depth-bounded N-hop upstream (consumers) and downstream (dependencies) impact from any Fact Sheet.
- **Arguments:**
  - `component_id` *(string, required)*
  - `depth` *(integer, 1..5, default `2`)*
  - `at` *(string, date, optional)* — Landscape at a future day instead of today

#### 6. `get_component_history`
Retrieve all immutable version snapshots (`component_versions`) for audit, diffing, and compliance reviews.
- **Arguments:**
  - `component_id` *(string, required)*

---

#### 6b. `get_technology_risks`
List Applications whose technology has no or soon ending vendor support, with level, cause and date (`SPEC-0026`).
- **Arguments:** `level` (`high` | `medium` | `low` | `unknown`), `domain_id`, `capability_id`, `team_id`, `until` (date), `limit` (1..200), all optional

#### 6c. `get_roadmap`
Planned development of the landscape: phases over time, planned changes, successors, initiatives, deviations and conflicts (`SPEC-0025`).
- **Arguments:** `from`, `to` (dates), `type`, `query`, `domain_id`, `capability_id`, `initiative_id`, `only` (`changes` | `deviations` | `conflicts`), `limit` (1..200), all optional
- Scenarios cannot be read or approved through MCP.

#### 6d. `list_my_tasks`
Tasks of the signed-in user (`SPEC-0027`). Survey answers are not available through MCP.
- **Arguments:** `status` (`open` | `done` | `cancelled` | `all`, default `open`)

### Write Tools (`Contributor`, `Architect`, or `Admin` Role Required)

#### 7. `upsert_component`
Create a new Fact Sheet (omit `id`) or update an existing Fact Sheet (provide `id` + `expected_version` for optimistic locking). Enforces mandatory `element_type_id`, strict `N-1` Capability levels, and all required custom attributes / Attribute Sets.
- **Arguments:**
  - `id` *(string, optional — omit to create)*
  - `type` *(string, required)*
  - `element_type_id` *(string, required for typed levels — look up via `eam://metamodel`)*
  - `parent_id` *(string, optional)*
  - `name` *(string, required)*
  - `description` *(string, optional)*
  - `lifecycle_phase` *(string, optional)*
  - `tags` *(string[], optional)*
  - `attributes` *(object, optional)*
  - `expected_version` *(integer, optional — optimistic lock on update)*
  - `change_reason` *(string, optional — recorded in `component_versions`)*

#### 8. `create_relation`
Create a versioned directed edge between two Fact Sheets (e.g. `CONSUMES_SERVICE`, `SUPPORTS_CAPABILITY`, `CONTAINS_APPLICATION`, `RUNS_ON`).
- **Arguments:**
  - `source_id` *(string, required)*
  - `target_id` *(string, required)*
  - `relation_type` *(string, required — look up via `eam://metamodel`)*
  - `attributes` *(object, optional)*
  - `change_reason` *(string, optional)*

---

## 4. Client Integration Examples

### OpenCode (`opencode.json`)
```json
{
  "mcp": {
    "panopticore": {
      "type": "remote",
      "url": "http://localhost:5173/mcp",
      "headers": {
        "Authorization": "Bearer ${PANOPTICORE_TOKEN}"
      }
    }
  }
}
```

### Quick Test via `curl`
```bash
# 1. Obtain Bearer JWT
TOKEN=$(curl -sS -X POST http://localhost:5173/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@panopticore.local","password":"admin123"}' | jq -r .access_token)

# 2. Initialize MCP session
curl -sS -X POST http://localhost:5173/mcp \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}' | jq .

# 3. Query Cloud vs. OnPrem Heatmap for your Capabilities
curl -sS -X POST http://localhost:5173/mcp \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc":"2.0",
    "id":2,
    "method":"tools/call",
    "params":{
      "name":"query_capability_heatmap",
      "arguments":{"metric":"hosting_model","mine":true}
    }
  }' | jq .
```

### Example Natural-Language Prompts for AI Agents
- *"Which Applications under my Level 2 Capability Merchandising are still OnPrem and scheduled for PhaseOut?"* → calls `query_capability_heatmap(metric="hosting_model", mine=true)`
- *"Show me the Schwarz ARM Macro Architecture and 2-hop upstream consumers of Article Service."* → calls `search_components` + `get_arm_context` + `get_impact_analysis`
- *"Register a new Platform Application 'SAP S/4HANA Retail' with Multi-Tenant model and link it to Merchandising."* → reads `eam://metamodel` + calls `upsert_component` + `create_relation`
