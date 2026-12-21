---
name: panopticore-adr
description: Author, query, and maintain Architecture Decision Records (ADRs) in PanoptiCore via MCP according to live admin-configured ADR types, mandatory core fields, and asset hierarchies.
---

# PanoptiCore Architecture Decision Records (ADR) Skill

Use this skill whenever the user wants to **create, update, review, or query Architecture Decision Records (ADRs)** in PanoptiCore via its native MCP server (`/mcp`).

## Mandatory Core Contract (Always Present on Every ADR)

Every ADR in PanoptiCore — regardless of ADR type — **always** has these immutable core fields:
- `component_id` *(required)*: Primary architecture asset UUID (`Application`, `Product`, `Capability`, `Domain`, `SoftwareComponent`, `MicroComponent`, `Platform`, etc.).
- `adr_type_key` *(required)*: Machine key of an admin-configured ADR type (e.g. `nygard_adr`, `madr`, `architecture_waiver`).
- `title` *(required)*: Concise, decision-oriented title (e.g. *"Use PostgreSQL JSONB for Dynamic Fact Sheet Attributes"*).
- `status`: `Draft` | `Proposed` | `Accepted` | `Deprecated` | `Rejected` (default to **`Proposed`** when drafting on behalf of a user unless explicitly asked for `Accepted` or `Draft`).
- `context` *(required Markdown)*: Context & Problem Statement.
- `decision` *(required Markdown)*: Concrete Decision / Outcome.
- Optional core fields: `related_component_ids[]`, `decision_date` (`YYYY-MM-DD`, auto-filled on `Accepted`), `deciders`, `tags[]`.

## Step-by-Step Workflow (Never Guess IDs or Schemas)

1. **Discover Live ADR Type Schemas:**
   - Call `list_adr_types()` (or read resource `eam://adr-types`).
   - Pick the best matching `adr_type_key` whose `allowed_meta_types` permits the target asset's type (empty = all types allowed).
   - Inspect `extra_sections[]` (note every `is_required: true` section key) and `custom_fields[]` (note every `is_required: true` field key, its `field_type`, and exact `options[].value` values for `select`/`multiselect`).

2. **Resolve Target Asset & Architecture Context:**
   - Call `search_components(query=...)` to obtain the exact `component_id` UUID (never fabricate UUIDs).
   - Optionally call `get_arm_context(application_id=...)` to identify affected neighboring systems to include in `related_component_ids`.
   - Call `list_adrs(component_id=..., include_descendants=true)` to check for existing or conflicting decisions on the asset and its hierarchy.

3. **Author Clean, UI-Compatible Markdown & Typed Fields:**
   - **No duplicate section headings:** PanoptiCore renders section headings (`Context`, `Decision`, and each `extra_sections[].label`) automatically in the UI. Do **not** start `context`, `decision`, or `extra_sections_data[key]` with `# Context` or `## Decision`.
   - Use crisp GFM Markdown (bullet lists, comparison tables, fenced code/Mermaid blocks).
   - Format `custom_fields_data` strictly by type:
     - `date`: `YYYY-MM-DD`
     - `select`: exact `option.value` string
     - `multiselect`: array of exact `option.value` strings
     - `checkbox`: boolean (`true`/`false`)
     - `number`: JSON number

4. **Persist via `upsert_adr`:**
   - Call `upsert_adr(...)` (omit `id` for creation; pass `id` + `expected_version` when updating).
   - Report back the generated human code (e.g. **`ADR-0004`**), linked asset name, status, and any follow-up actions.
