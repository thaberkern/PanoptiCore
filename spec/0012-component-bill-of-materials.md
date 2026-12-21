# SPEC-0012: Component Bill of Materials (SBOM), CycloneDX/SPDX Import & Cross-Inventory BOM Filtering

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0004](../adr/0004-native-mcp-server.md)
- **Related Specs:** [SPEC-0007](./0007-advanced-inventory-filters.md), [SPEC-0009](./0009-generic-public-rest-api.md), [SPEC-0011](./0011-inventory-list-tree-and-columns.md)

---

## 1. Purpose

Allow technical architecture components (`Application`, `SoftwareComponent`, `MicroComponent`) to store a **Software Bill of Materials (SBOM / BOM)** capturing frameworks, libraries, runtimes, versions, vendors, licenses, and Package URLs (`purl`).

BOM items are **not** shown as first-class Fact Sheets in the main Inventory or ARM diagrams (avoiding inventory clutter), yet users and AI agents can **filter any Inventory view** for questions such as:
> *"Show me all Applications using framework `abc` in version `1.5.19` (or `< 1.5.20`)."*

---

## 2. Data Model (Migration `0009_component_boms`)

Table `component_bom_entries`:
- `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
- `component_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE`
- `name TEXT NOT NULL` (e.g., `spring-boot`, `vue`, `log4j-core`)
- `version TEXT NOT NULL` (e.g., `1.5.19`)
- `vendor TEXT NOT NULL DEFAULT ''` (publisher / manufacturer / namespace)
- `package_type TEXT NOT NULL DEFAULT 'library'` (`framework` | `library` | `runtime` | `os` | `container`)
- `purl TEXT NOT NULL DEFAULT ''` (Package URL per CycloneDX / SPDX)
- `license TEXT NOT NULL DEFAULT ''` (SPDX license expression, e.g. `Apache-2.0`, `MIT`)
- `source TEXT NOT NULL DEFAULT 'manual'` (`manual` | `cyclonedx` | `spdx`)
- `created_at`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`

Indexes:
- `idx_bom_component_id (component_id)`
- `idx_bom_name_lower (LOWER(name))`
- `idx_bom_name_version (LOWER(name), version)`
- `idx_bom_vendor_lower (LOWER(vendor))`

---

## 3. Ingestion & Management APIs

### 3.1 REST Endpoints (`/api/v1/components/{id}/bom`)
- `GET /api/v1/components/{id}/bom?include_children=true`
  - Returns direct BOM entries for the component plus (when `include_children=true`) rolled-up entries from descendant `SoftwareComponent` and `MicroComponent` entities (`CONTAINS_COMPONENT` / `CONTAINS_MICROCOMPONENT`), each annotated with `source_component_id` and `source_component_name`.
- `POST /api/v1/components/{id}/bom`
  - Manually adds one BOM entry (`name`, `version`, `vendor`, `package_type`, `license`, `purl`).
- `DELETE /api/v1/components/{id}/bom/{entryId}`
  - Removes one BOM entry.
- `PUT /api/v1/components/{id}/bom/import?mode=replace|merge`
  - Auto-detects and ingests:
    1. **CycloneDX JSON** (`bomFormat: "CycloneDX"`, `components[]`)
    2. **SPDX JSON** (`spdxVersion`, `packages[]`)
    3. **PanoptiCore Simple JSON** (`entries[]`)
  - Designed for automated CI/CD push via M2M PATs (`SPEC-0009`).

---

## 4. Cross-Inventory BOM Filtering (Hierarchy Rollup & SemVer)

Extends `SPEC-0007` (`AdvancedFilter`), `POST /api/v1/components/query`, `POST /api/v1/components/tree`, and MCP (`query_components` + `search_bom`):

### 4.1 Filter Fields & Correlated Matching
- **`bom:package` (Correlated Rule — Primary):** Matches a single BOM entry where `name`, `version` (with operator), and optional `vendor` **all match the same BOM row**, preventing false positives when an app uses `abc@2.0.0` and `xyz@1.5.19`.
  - Value object: `{ "name": "abc", "version_op": "eq|neq|prefix|lt|lte|gt|gte", "version": "1.5.19", "vendor": "optional" }`
- **Individual BOM fields:** `bom:name`, `bom:version`, `bom:vendor`, `bom:license`.

### 4.2 SemVer-Aware Version Comparison
- Exact (`eq`, `neq`), prefix/substring (`prefix`, `contains`), and **numeric SemVer comparison** (`lt`, `lte`, `gt`, `gte`) parsing `major.minor.patch` (ignoring leading `v` and handling pre-release suffixes cleanly so `1.10.0 > 1.5.19`).

### 4.3 Hierarchy Rollup
- When evaluating BOM rules against an `Application` (or `Product`), matches are rolled up across:
  - The component's own BOM entries, AND
  - BOM entries of all descendant `SoftwareComponent` and `MicroComponent` entities linked via `CONTAINS_COMPONENT` / `CONTAINS_MICROCOMPONENT` (and `CONTAINS_APPLICATION` for `Product`).

---

## 5. Frontend UX (Onyx)

1. **Fact Sheet Detail (`ComponentDetailView.vue`):**
   - New **"Bill of Materials (SBOM)"** tab on `Application`, `SoftwareComponent`, and `MicroComponent` Fact Sheets.
   - Displays BOM entries (`OnyxTable`: Name, Version, Vendor, Type, License, Source, Origin Component link), toggle *"Include Sub-Components"*, manual add form, and **"Import CycloneDX / SPDX JSON"** file uploader.
2. **Inventory Filter (`AdvancedFilterBar.vue`):**
   - Dedicated **"Bill of Materials (SBOM)"** optgroup including the correlated **`BOM Package + Version`** rule (Name input + Version operator `= | ≠ | Prefix | < | ≤ | > | ≥` + Version input + optional Vendor), fully combinable via `AND` / `OR`, URL-shareable, and savable as a filter preset.
