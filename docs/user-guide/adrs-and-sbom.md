# Architecture Decision Records (ADRs) & Component SBOM

## Architecture Decision Records (`/adrs`)

PanoptiCore treats ADRs as first-class governance artifacts linked directly to Fact Sheets.

### Core Contract & Configurable Types
Every ADR shares immutable core fields:
- `adr_number` (auto-assigned, e.g. `ADR-0001`), `title`, `status` (`Draft`, `Proposed`, `Accepted`, `Deprecated`, `Rejected`)
- `component_id` (primary asset) and `related_component_ids`
- `decision_date`, `deciders`, `context`, `decision`, `tags`

Administrators can configure **ADR Types** (seeded with `nygard_adr`, `madr`, and `architecture_waiver`) to add structured `extra_sections` and typed `custom_fields`.

### Global Directory & Asset Rollup

![Global ADR directory with status chips](/images/adr-directory.png)
- **Global Directory (`/adrs`):** Search all ADRs across the organization, filter by ADR type, and narrow the list with the status chips (each shows its count). Click a row to expand the full decision.
- **Fact Sheet `ADRs` Tab:** View decisions attached to an asset, and toggle **Include descendant assets (rollup)** (`?include_descendants=true`) to roll up ADRs from child Products, Applications, or Components. **New ADR** opens the same dialog as in the global directory.

![ADRs tab on a Fact Sheet](/images/fact-sheet-adrs.png)

---

## Component Bill of Materials (SBOM)

Track third-party frameworks, libraries, and packages on `Application`, `Product`, `SoftwareComponent`, and `MicroComponent` Fact Sheets.

### Importing & Managing BOMs
Open the **Bill of Materials (SBOM)** tab on a component's Fact Sheet to:

![Bill of Materials tab with rollup from sub-components](/images/fact-sheet-sbom.png)

- Filter packages, and add entries manually with **Add entry** (`name`, `version`, `package_type`, `vendor`, `license`, `purl`).
- **Import SBOM** (CycloneDX or SPDX as JSON) via the toolbar (choose *Replace BOM* or *Merge into BOM*) or the REST API (`PUT /api/v1/components/{id}/bom/import`).

### Cross-Inventory SemVer Filtering
In **Inventory → Advanced Filters**, use `bom:name`, `bom:vendor`, `bom:license`, and SemVer operators (`eq`, `lt`, `lte`, `gt`, `gte`, `prefix`) to answer questions like:
> *"Which Applications or Products transitively depend on `log4j-core < 2.17.1`?"*

PanoptiCore automatically rolls up BOM matches from `MicroComponent` and `SoftwareComponent` up to `Application` and `Product`.
