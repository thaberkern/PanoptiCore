# SPEC-0017: Architecture Decision Records (ADRs) & Configurable Record Types

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0004](../adr/0004-native-mcp-server.md)
- **Related Specs:** [SPEC-0003](./0003-custom-attributes.md), [SPEC-0006](./0006-left-sidebar-navigation.md), [SPEC-0009](./0009-generic-public-rest-api.md)

---

## 1. Purpose

Enable storing, governing, browsing, and AI-assisted authoring of **Architecture Decision Records (ADRs)** directly inside PanoptiCore. ADRs are always linked to a primary architecture asset (`Capability`, `Product`, `Application`, `SoftwareComponent`, `MicroComponent`, `Domain`, `Team`, `Platform`, etc.), support optional secondary related assets and hierarchical child rollups, and allow administrators to define custom **ADR Types** extending a mandatory, immutable core structure.

---

## 2. Core Structure vs. Admin-Configurable ADR Types

### 2.1 Mandatory Core Fields (Present in Every ADR Type — Non-Deletable)

Every ADR across all types shares a guaranteed core contract so search, filtering, Fact Sheet rendering, REST clients, and AI agents can rely on stable fields:

- **Core Header Metadata:**
  - `id` (UUID), `adr_number` (auto-incrementing integer formatted as `ADR-0001`, `ADR-0002`, ...)
  - `title` (`TEXT NOT NULL`, required)
  - `adr_type_id` (`UUID NOT NULL REFERENCES adr_types(id)`)
  - `status` (`Draft` | `Proposed` | `Accepted` | `Deprecated` | `Rejected`, default `Draft`)
  - `component_id` (`UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE` — mandatory primary asset)
  - `related_component_ids` (`UUID[]` — optional additional affected assets)
  - `decision_date` (`DATE NULL`; auto-populated to today when status transitions to `Accepted` if unset)
  - `deciders` (`TEXT NOT NULL DEFAULT ''`)
  - `tags` (`TEXT[] NOT NULL DEFAULT '{}'`)
  - `created_by`, `updated_by`, `version` (`BIGINT`, `ETag`/`If-Match`), `created_at`, `updated_at`
- **Core Markdown Content Sections (Always Required):**
  - `context` (**Context & Problem Statement**, Markdown, required)
  - `decision` (**Decision / Outcome**, Markdown, required)

### 2.2 Admin-Configurable Extensions per ADR Type (`adr_types`)

Administrators create and edit ADR types under `/admin` → **ADR Types**. Only additional type-specific elements are configured per type:

- `key` (unique machine key, e.g. `nygard_adr`, `madr`, `architecture_waiver`)
- `name`, `description`, `color_token`
- `allowed_meta_types` (`TEXT[]`, empty = allowed on all Fact Sheet types)
- **`extra_sections` (`JSONB`):** Ordered list of additional Markdown sections `[{ key, label, description, placeholder, is_required, sort_order }]`
- **`custom_fields` (`JSONB`):** Ordered list of additional typed fields `[{ key, label, field_type, options[], is_required, sort_order }]` supporting `text` | `number` | `select` | `multiselect` | `date` | `checkbox` | `url`

### 2.3 Seeded Default ADR Types

1. **Standard Architecture Decision (`nygard_adr`):**
   - Extra Sections: `consequences` (*Consequences*)
   - Custom Fields: `decision_impact` (`select`: `Low`, `Medium`, `High`), `review_date` (`date`)
2. **MADR (`madr`):**
   - Extra Sections: `decision_drivers` (*Decision Drivers*), `considered_options` (*Considered Options*), `consequences` (*Consequences*)
   - Custom Fields: `cost_impact` (`select`: `Neutral`, `Savings`, `Additional Cost`)
3. **Architecture / Security Waiver (`architecture_waiver`):**
   - Extra Sections: `risk_assessment` (*Risk Assessment*, required), `compensating_controls` (*Compensating Controls & Remediation Plan*, required)
   - Custom Fields: `risk_level` (`select`: `Low`, `Medium`, `High`, `Critical`, required), `valid_until` (`date`, required), `approved_by` (`text`)

---

## 3. Data Model (Migration `0012_adrs`)

- `adr_types`: `id UUID PRIMARY KEY`, `key TEXT UNIQUE NOT NULL`, `name TEXT NOT NULL`, `description TEXT NOT NULL DEFAULT ''`, `color_token TEXT NOT NULL DEFAULT 'info'`, `allowed_meta_types TEXT[] NOT NULL DEFAULT '{}'`, `extra_sections JSONB NOT NULL DEFAULT '[]'`, `custom_fields JSONB NOT NULL DEFAULT '[]'`, `created_at`, `updated_at`.
- `architecture_decisions`: `id UUID PRIMARY KEY`, `adr_number INTEGER UNIQUE NOT NULL`, `adr_type_id UUID NOT NULL REFERENCES adr_types(id)`, `component_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE`, `related_component_ids UUID[] NOT NULL DEFAULT '{}'`, `title TEXT NOT NULL`, `status TEXT NOT NULL DEFAULT 'Draft'`, `decision_date DATE NULL`, `deciders TEXT NOT NULL DEFAULT ''`, `context TEXT NOT NULL`, `decision TEXT NOT NULL`, `extra_sections_data JSONB NOT NULL DEFAULT '{}'`, `custom_fields_data JSONB NOT NULL DEFAULT '{}'`, `tags TEXT[] NOT NULL DEFAULT '{}'`, `created_by TEXT NOT NULL DEFAULT ''`, `updated_by TEXT NOT NULL DEFAULT ''`, `version BIGINT NOT NULL DEFAULT 1`, `created_at`, `updated_at`.

---

## 4. REST API (`/api/v1`) & Native MCP Integration (`/mcp`)

All endpoints strictly conform to [`SPEC-0009`](./0009-generic-public-rest-api.md):

- **ADR Types (Admin):**
  - `GET /api/v1/admin/adr-types` (`Viewer+`, paginated)
  - `POST /api/v1/admin/adr-types` (`Admin`)
  - `PUT / PATCH /api/v1/admin/adr-types/{id}` (`Admin`)
  - `DELETE /api/v1/admin/adr-types/{id}` (`Admin`, returns `409 Conflict` if referenced by ADRs)
- **ADRs:**
  - `GET /api/v1/adrs` (`Viewer+`, paginated) — supports `?q=`, `?component_id=`, `?include_descendants=true|false`, `?adr_type_id=`, `?adr_type_key=`, `?status=`, `?limit=`, `?offset=`
  - `POST /api/v1/adrs` (`Contributor+`) — validates core fields, `allowed_meta_types`, and required type-specific `extra_sections` & `custom_fields`
  - `GET /api/v1/adrs/{id}` (`Viewer+`, sets `ETag`)
  - `PUT / PATCH /api/v1/adrs/{id}` (`Contributor+`, `If-Match`)
  - `DELETE /api/v1/adrs/{id}` (`Architect+`)
- **Native MCP (`/mcp`):**
  - Resources: `eam://adr-types`, `eam://adrs/{id}`
  - Tools: `list_adr_types`, `list_adrs`, `get_adr`, `upsert_adr`

---

## 5. AI Agent Skill (OpenCode & Claude Code)

A unified agent skill is provided at `.claude/skills/panopticore-adr/SKILL.md` (natively discovered by both **Claude Code** and **OpenCode**) and mirrored at `.opencode/skills/panopticore-adr/SKILL.md`. It instructs agents to:
1. Discover live ADR type schemas via `list_adr_types` / `eam://adr-types`.
2. Resolve target `component_id`, related assets (`search_components`, `get_arm_context`), and existing ADRs (`list_adrs` with `include_descendants: true`).
3. Author clean GFM Markdown for `context`, `decision`, and `extra_sections_data` without redundant top-level headings, and validate typed `custom_fields_data`.
4. Persist via `upsert_adr` (defaulting to status `Proposed`).

---

## 6. Frontend UX (Harbor Mint / Onyx UI)

1. **Asset Fact Sheet (`ComponentDetailView.vue`):** Embedded **Architecture Decision Records** section showing direct ADRs + toggle for **Include descendant assets (Rollup)**, interactive detail modal/drawer, and inline **+ New ADR** editor dynamically rendering core fields + type-specific extra sections & custom fields.
2. **Global ADR Directory (`/adrs` → `AdrListView.vue` + Sidebar item):** Searchable & filterable across all assets, status pills, ADR types, and quick creation.
3. **Admin UI (`/admin` → Tab *ADR Types*):** `AdminAdrTypesManager.vue` for creating/editing ADR types, extra Markdown sections, and custom fields.
