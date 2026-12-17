# SPEC-0014: 4-Phase Admin CSV Import Wizard (Capability Map First, Extensible to All Inventory Types)

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md)
- **Related Specs:** [SPEC-0002](./0002-hierarchical-capability-maps.md), [SPEC-0003](./0003-custom-attributes.md), [SPEC-0004](./0004-element-types-and-attribute-sets.md), [SPEC-0013](./0013-high-performance-scaling-architecture.md)

---

## 1. Purpose

Provide an Admin-only, Meta-Model-driven **4-Phase CSV Import Wizard** (`/admin` → *CSV Import* tab) capable of importing any inventory Fact Sheet type—starting with **Hierarchical Capability Maps**—with full column mapping, discrete value mapping, dry-run validation, reusable mapping templates, and versioned audit trails.

---

## 2. The 4 Import Phases

### Phase 1: File Upload & Configuration
- **Target Meta-Type Selector:** Defaults to `Capability` (Capability Map); designed generically for `Product`, `Application`, `SoftwareComponent`, `MicroComponent`, etc.
- **Capability Hierarchy Mode** (when `meta_type = Capability`):
  - **Wide Format:** Separate columns per level (`Level 1`, `Level 2`, `Level 3`, …). Each row defines a hierarchy path and automatically creates/resolves parent Capabilities top-down.
  - **Parent-Reference Format:** Columns for `Name`, `Level`, and `Parent Name / External ID`. Rows are sorted and processed top-down (`Level 1 -> Level N`).
- **Existing Record Strategy:**
  - **`upsert`** *(default)*: Update existing matching Fact Sheets (recording new `component_versions` snapshots) and create missing ones.
  - **`skip`**: Leave existing matching Fact Sheets untouched and create only new ones.
- **Optional Template Load:** Apply a saved mapping template (`csv_import_templates`) to pre-fill Phase 2 & Phase 3.
- **API (`POST /api/v1/admin/imports/csv/parse`):** Auto-detects delimiter (`,` / `;` / `\t`), strips UTF-8 BOM, stores the parsed session temporarily, and returns `session_id`, `headers[]`, `row_count`, and a 5-row preview.

### Phase 2: Column Mapping (CSV Headers → Inventory Asset Fields)
- Map each CSV header to a PanotpiCore target field (or *Ignore*):
  - **Fixed & Hierarchy Fields:** `name`, `description`, `lifecycle_phase`, `element_type_id`, `tags`, `external_id`, plus Capability hierarchy fields (`level_1`..`level_X` for Wide mode, or `level_number` + `parent_ref` for Parent-Reference mode).
  - **Custom Attributes (`attr:<key>`):** Dynamically loaded from `/api/v1/metamodel` with `*` required indicators.
  - **Optional Fallback Defaults:** Set a constant fallback (e.g., default `element_type_id = Core Capability` or `lifecycle_phase = Active`) when the CSV omits a required column.
- Auto-matches headers by exact/normalized field key or label.

### Phase 3: Value Mapping (Distinct CSV Values → Allowed Target Values)
- For every mapped discrete target field (`lifecycle_phase`, `element_type_id`, and Custom Attributes of type `select`, `radio`, `multiselect`, `checkbox`):
  - **API (`POST /api/v1/admin/imports/csv/{sessionId}/distinct-values`):** Returns all distinct raw values observed in the uploaded CSV column.
  - UI displays a mapping table (`CSV Value` → dropdown of allowed PanotpiCore values), auto-matching case-insensitive exact matches and highlighting unmapped values (e.g. `"Aktiv"` → `"Active"`, `"Kern"` → `Core Capability`, `"Ja"` → `true`).
- Optional **"Save as Import Template"** action persists `column_mapping` + `value_mapping` + `hierarchy_mode` into `csv_import_templates` for recurring imports.

### Phase 4: Dry-Run Validation & Import Execution
1. **Dry-Run (`POST /api/v1/admin/imports/csv/{sessionId}/validate`):**
   - Validates every transformed row against strict `N-1` Capability hierarchy rules, mandatory `element_type_id`, and all required Custom Attributes / Attribute Sets.
   - Displays counts for **To Create**, **To Update**, **To Skip**, and **Row Errors** (with row number and clear error message).
2. **Execute (`POST /api/v1/admin/imports/csv/{sessionId}/execute`):**
   - Executes top-down (`Level 1 -> Level N`), writing immutable `component_versions` snapshots (`change_reason: "CSV Import: <filename>"`).
   - Returns summary counts (`created`, `updated`, `skipped`, `failed`) plus downloadable CSV error rows if any rows failed.
   - Large files (`> 1,000` rows) integrate with `SPEC-0013` async job polling.

---

## 3. Data Model (Migration `0011_csv_import_templates`)

Table `csv_import_templates`:
- `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
- `name TEXT NOT NULL UNIQUE`
- `meta_type_key TEXT NOT NULL REFERENCES meta_types(key) ON DELETE CASCADE`
- `hierarchy_mode TEXT NOT NULL DEFAULT 'wide'` (`wide` | `parent_ref` | `flat`)
- `duplicate_strategy TEXT NOT NULL DEFAULT 'upsert'` (`upsert` | `skip`)
- `column_mapping JSONB NOT NULL DEFAULT '{}'::JSONB`
- `value_mapping JSONB NOT NULL DEFAULT '{}'::JSONB`
- `default_values JSONB NOT NULL DEFAULT '{}'::JSONB`
- `created_by TEXT NOT NULL`
- `created_at`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`

REST Endpoints (`RoleAdmin`):
- `GET / POST /api/v1/admin/imports/templates`
- `PUT / DELETE /api/v1/admin/imports/templates/{id}`
