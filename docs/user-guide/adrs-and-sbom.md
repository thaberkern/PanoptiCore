# Architecture Decision Records (ADRs) & Component SBOM

## Architecture Decision Records (`/adrs`)

PanoptiCore treats ADRs as first-class governance artifacts linked directly to Fact Sheets.

### Core Contract & Configurable Types
Every ADR shares immutable core fields:
- `adr_number` (auto-assigned, e.g. `ADR-0001`), `title`, `status` (`Proposed`, `Accepted`, `Deprecated`, `Superseded`)
- `component_id` (primary asset) and `related_component_ids`
- `decision_date`, `deciders`, `context`, `decision`, `tags`

Administrators can configure **ADR Types** (seeded with `nygard_adr`, `madr`, and `architecture_waiver`) to add structured `extra_sections` and typed `custom_fields`.

### Global Directory & Asset Rollup
- **Global Directory (`/adrs`):** Search all ADRs across the organization and filter by status, ADR type, or asset.
- **Fact Sheet `ADRs` Tab:** View decisions attached to an asset, and toggle **Include Descendants** (`?include_descendants=true`) to roll up ADRs from child Products, Applications, or Components.

---

## Component Bill of Materials (SBOM)

Track third-party frameworks, libraries, and packages on `Application`, `Product`, `SoftwareComponent`, and `MicroComponent` Fact Sheets.

### Importing & Managing BOMs
Open the **SBOM** tab on a component's Fact Sheet to:
- Add or edit BOM entries manually (`name`, `version`, `package_manager`, `vendor`, `license`).
- **Import CycloneDX or SPDX JSON** directly via the UI or REST API (`POST /api/v1/components/{id}/bom/import`).

### Cross-Inventory SemVer Filtering
In **Inventory → Advanced Filters**, use `bom:name`, `bom:vendor`, `bom:license`, and SemVer operators (`eq`, `lt`, `lte`, `gt`, `gte`, `prefix`) to answer questions like:
> *"Which Applications or Products transitively depend on `log4j-core < 2.17.1`?"*

PanoptiCore automatically rolls up BOM matches from `MicroComponent` and `SoftwareComponent` up to `Application` and `Product`.
