# Native MCP Server (`/mcp`)

PanoptiCore exposes a **native Model Context Protocol (MCP) server** directly from the Go backend (`ADR-0004`) so AI coding assistants (**OpenCode**, **Claude Code**) and automation workflows can query, analyze, and update EAM & Schwarz ARM data.

## Endpoint, Transport & Authentication

| Property | Value |
| :--- | :--- |
| **Endpoint** | `POST /mcp` (JSON-RPC 2.0) & `GET /mcp` (discovery metadata) |
| **Transport** | Streamable HTTP (`application/json`, JSON-RPC 2.0) |
| **Protocol Version** | `2025-03-26` |
| **Server Name** | `panopticore-mcp` |
| **Authentication** | `Authorization: Bearer <JWT or pc_pat_...>` |

Every MCP request uses the same `Authenticator` and RBAC rules as `/api/v1`:
- **`Viewer`:** Read all MCP Resources and invoke read/analytics Tools.
- **`Contributor`, `Architect`, `Admin`:** Additionally invoke write Tools (`upsert_component`, `create_relation`, `upsert_adr`, `confirm_quality_seal`). Every write records an immutable version snapshot attributed to the authenticated user.

---

## Available MCP Resources

### Static Resources (`resources/list`)
| URI | Description |
| :--- | :--- |
| `eam://metamodel` | Complete meta-model: `types`, `relation_types`, `capability_levels`, `element_types`, `attributes`, and `attribute_sets`. |
| `eam://capabilities/map` | Full hierarchical Business Capability Map (`L1..LX`) with rolled-up Applications and heatmaps. |
| `eam://adr-types` | Admin-configured Architecture Decision Record types, sections, and custom fields. |

### Parameterized URI Templates (`resources/templates/list`)
| URI Template | Description |
| :--- | :--- |
| `eam://components/{id}` | Single Fact Sheet with metadata, custom `attributes`, `relations[]`, and `subscriptions[]`. |
| `eam://arm/product/{id}` | Operational Schwarz ARM graph (`AutoDiagramDTO`) for an Application/Product. |
| `eam://arm/domain/{id}` | Scaled Schwarz ARM Domain landscape graph (`AutoDiagramDTO`). |
| `eam://adrs/{id}` | Single Architecture Decision Record with core fields and custom sections. |

---

## Available MCP Tools (`tools/list`)

### Read & Analytics Tools
- `search_components` — Full-text and facet search across Fact Sheets.
- `query_components` — Advanced boolean (`AND`/`OR`) filter query across fixed fields, `attr:<key>`, `meta:*`, and `bom:*`.
- `search_bom` — Cross-inventory SBOM & SemVer search with automatic hierarchy rollup.
- `get_arm_context` — Complete Schwarz ARM Macro Architecture context for an Application.
- `generate_arm_diagram` — Auto-generate ARM diagram graph (`product` or `domain` scope).
- `query_capability_heatmap` — Dynamic hierarchical Capability Map rollup & heatmap (`hosting_model`, `lifecycle`, `mine`, etc.).
- `get_impact_analysis` — N-hop (`1..5`) upstream/downstream dependency impact analysis.
- `get_technology_risks` — Applications on technology without or with soon ending support (`SPEC-0026`).
- `get_roadmap` — Planned changes, initiatives, deviations and conflicts (`SPEC-0025`). ARM, heatmap and impact tools accept `at` for a future day.
- `list_my_tasks` — Open tasks of the signed-in user (`SPEC-0027`).
- `get_component_history` — Immutable `component_versions` audit history.
- `evaluate_kpis` / `get_kpi_trend` — Live EAM KPI evaluation and historical trend snapshots (`SPEC-0010`).
- `list_adr_types` / `list_adrs` / `get_adr` — Query ADR types and Architecture Decision Records (`SPEC-0017`).

### Write Tools (`Contributor+`)
- `upsert_component` — Create or update a Fact Sheet (with `expected_version` optimistic locking).
- `create_relation` — Create a validated directed relation between two Fact Sheets.
- `upsert_adr` — Create or update an ADR conforming to its `adr_type` schema.
- `confirm_quality_seal` — Confirm the Quality Seal for an owned asset (`SPEC-0018`).

---

## Connecting OpenCode / Claude Code

Add the PanoptiCore MCP endpoint to your agent's MCP configuration using a Personal Access Token (`pc_pat_...`):

```json
{
  "mcp": {
    "panopticore": {
      "type": "remote",
      "url": "https://panopticore.example.com/mcp",
      "headers": {
        "Authorization": "Bearer pc_pat_YOUR_TOKEN"
      }
    }
  }
}
```

> [!TIP]
> PanoptiCore also ships a dedicated **ADR authoring skill** (`panopticore-adr`) under `.opencode/skills/panopticore-adr/SKILL.md` and `.claude/skills/panopticore-adr/SKILL.md`.
