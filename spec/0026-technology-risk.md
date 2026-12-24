# SPEC-0026: Technology Risk & End of Support

- **Status:** Implemented (v0.21.0)
- **Related ADRs:** [ADR-0008](../adr/0008-external-data-sources.md), [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0004](../adr/0004-native-mcp-server.md)
- **Related Specs:** [SPEC-0007](./0007-advanced-inventory-filters.md), [SPEC-0010](./0010-data-driven-eam-kpis.md), [SPEC-0012](./0012-component-bill-of-materials.md), [SPEC-0013](./0013-high-performance-scaling-architecture.md), [SPEC-0025](./0025-roadmap-and-scenarios.md), [SPEC-0027](./0027-surveys-and-tasks.md)

---

## 1. Purpose & Scope

PanoptiCore stores which frameworks, runtimes and databases an application uses in which version, but not whether the vendor still supports them. This spec connects BOM entries with support dates and answers:

- Which applications run on technology without support, today or within the next twelve months?
- Which business capabilities are affected?
- Which technology and version is used where?

| Stage | Content |
| :--- | :--- |
| **1 – End of support** | Technology catalog, matching with BOM entries, risk per asset, evaluation |
| **2 – Vulnerabilities** | Known vulnerabilities for packages with a Package URL |

**Out of scope:** scanning of servers, containers or repositories, replacing a vulnerability management tool, license compliance, approved technology standards (technology radar), upgrade planning (see [SPEC-0025](./0025-roadmap-and-scenarios.md)).

### 1.1 Decisions

| Topic | Decision |
| :--- | :--- |
| Source for support dates | Public catalog of [endoflife.date](https://endoflife.date/docs/api/v1/), optional and off by default. Own entries and file upload always work |
| Privacy | Stage 1 only downloads the catalog. No inventory data leaves PanoptiCore |
| Matching | By Package URL and name with fixed rules. Uncertain matches are suggested, never applied automatically |
| Unknown technology | Shown as *unknown*, never as *no risk* |
| Lifecycle phase | `EndOfLife` of a Fact Sheet stays independent. It describes the application, not its technology |

### 1.2 Current State

1. BOM entries contain name, version, vendor, `package_type`, `purl` and license, maintained manually or by CycloneDX and SPDX import. Entries of child components are rolled up.
2. The filter `bom:package` finds a package and compares versions numerically.
3. `ITComponent` has no version, and the UI does not show a BOM for it. `RUNS_ON` connects applications with IT components and platforms.
4. The KPI `eol_risk_pct` only counts Fact Sheets in the lifecycle phase `EndOfLife`.

---

## 2. Technology Catalog

- **Product:** name, vendor, category, aliases, Package URL patterns. Example: `PostgreSQL`.
- **Release cycle:** version prefix, release date, end of active support, end of security support, end of paid extended support, latest version. Example: `16`.
- Dates can be a day, *ended without known date*, *still supported* or *unknown*. The source uses all of these forms.

### 2.1 Sources

| Source | Purpose |
| :--- | :--- |
| **Online catalog** | Daily download, switched on by an admin |
| **File upload** | The same format as a file, for systems without internet access |
| **Own entries** | Internal frameworks and commercial software that is missing in the catalog |

- An own entry with the same product and cycle has priority, for example for a contract with extended support. The value of the catalog stays visible.
- An update replaces the catalog completely or not at all. If more than 10 % of the used products would disappear, the update stops and waits for confirmation by an admin.
- If the source is not reachable, the last state remains in use. The page shows its date, and a warning appears after 14 days.
- The API of endoflife.date is labeled as beta. The format is therefore read in one place (`internal/tech`) and checked strictly. Endpoint, format and license notice are verified at the start of the implementation.

### 2.2 Matching

A BOM entry gets a product in this order:

1. manual assignment by a user
2. Package URL without version
3. exact name or alias, regardless of case, together with a compatible `package_type`

- The cycle is the longest version prefix that matches at a separator. `16.4` belongs to `16`, `1.10.2` to `1.10` and not to `1.1`.
- Entries without a match appear under *Unassigned* with up to three suggestions, sorted by number of affected applications.
- An assignment applies to all entries with the same name, vendor and package type, also in future imports. Entries can be marked as *not relevant*, for example small libraries.
- Libraries without a catalog product count as *not covered* and do not dominate the evaluation. Runtimes, operating systems, databases and frameworks without a match count as *unknown*.

---

## 3. Risk

### 3.1 Levels

| Level | Condition (defaults) |
| :--- | :--- |
| **High** | Security support has ended |
| **Medium** | Security support ends within 12 months, or a cycle has only paid extended support left |
| **Low** | Security support continues for more than 12 months |
| **Unknown** | No product, no matching cycle or no date |

- Admins can change the period for *Medium*. For cycles with a contract for extended support, the end of the contract counts.
- The level depends on the date and is recalculated daily, and after changes of BOM, assignment or catalog.

### 3.2 Roll-up

- The level of an asset is the highest of its own BOM entries, its child components and the platforms and IT components it runs on. The Fact Sheet always names the entry and path that caused it.
- *Unknown* is shown in addition with the number of entries and does not raise or lower the level.
- Domains, products, teams and capabilities show the number of applications per level.
- `ITComponent` gets the BOM tab, so that databases and servers can be recorded with their version.

### 3.3 Accepted Risks

- An Architect can accept a risk for one asset and product with a reason and an end date of at most 12 months.
- The level stays visible and is marked as accepted. KPIs can include or exclude accepted risks.
- After the end date, or if the version changes, the acceptance no longer applies.

---

## 4. Stage 2: Vulnerabilities

- Source is [OSV](https://google.github.io/osv.dev/api/). Only entries with a Package URL and exact version are checked.
- A query tells the service which packages are used. The function is therefore off by default. The admin page explains this before activation. The alternative is a local copy of the data for the used ecosystems, without queries about individual packages.
- Stored per finding: ID, aliases such as CVE, severity, fixed version, first seen, last checked.
- The Fact Sheet shows findings per BOM entry. A finding with severity *Critical* or *High* raises the asset to *High*.
- License and limits of the data are clarified before stage 2 starts.
- PanoptiCore names the date of the last check. It never states that a package is free of vulnerabilities, only that none are known.

---

## 5. Roles

| Action | Role |
| :--- | :--- |
| View risks and catalog | Viewer+ |
| Assign entries to products | Contributor+ |
| Accept risks, maintain own catalog entries | Architect+ |
| Switch sources on, upload files, change limits | Admin |

---

## 6. Data Model

| Table | Columns |
| :--- | :--- |
| `tech_products` | `id`, `key`, `name`, `vendor`, `category`, `source` (`catalog`, `custom`) |
| `tech_product_identifiers` | `product_id`, `kind` (`purl`, `alias`), `value` |
| `tech_cycles` | `product_id`, `cycle`, `source`, `released_on`, `active_support`, `security_support`, `extended_support`, `latest_version` |
| `tech_assignments` | `name`, `vendor`, `package_type`, `product_id` or `ignored`, `created_by`, `created_at` |
| `tech_risks` | `component_id`, `level`, `unknown_count`, `cause` (JSONB), `next_change_on`, `calculated_at` |
| `tech_risk_acceptances` | `id`, `component_id`, `product_id`, `cycle`, `reason`, `valid_until`, `created_by`, `created_at` |
| `tech_sources` | `key`, `enabled`, `last_success_at`, `last_error`, `catalog_hash` |
| `bom_vulnerabilities` | Stage 2 |

- `tech_risks` holds the calculated result, so inventory, filters and KPIs with 30,000 assets do not calculate it per request. `next_change_on` limits the daily run to assets whose level can change.
- The calculation is a pure function in `internal/tech`. Only one instance runs updates and recalculation at a time (advisory lock).
- The migration is idempotent. `PostgresStore` and `MemoryStore` get the same methods.

---

## 7. API & Integration

| Endpoint | Role | Purpose |
| :--- | :--- | :--- |
| `GET /api/v1/technologies?q=&category=&level=` | Viewer+ | Used technologies with cycles, dates and number of assets |
| `GET /api/v1/technologies/{id}/usage` | Viewer+ | Assets per version |
| `GET /api/v1/technology-risks?level=&domain=&capability=&team=&until=` | Viewer+ | Assets with level and cause |
| `GET /api/v1/technologies/unassigned`, `PUT /api/v1/technologies/assignments` | Viewer+ / Contributor+ | Matching |
| `POST /api/v1/components/{id}/risk-acceptances`, `DELETE …/{acceptanceId}` | Architect+ | Accepted risks |
| `POST`, `PATCH`, `DELETE /api/v1/technologies/custom` | Architect+ | Own entries |
| `GET`, `PUT /api/v1/admin/technology-sources`, `POST …/refresh`, `POST …/upload` | Admin | Sources |

- **Filter:** `tech:risk`, `tech:product` and `tech:support_ends_before` in the inventory and in `POST /api/v1/components/query`.
- **Column:** *Technology risk* in the inventory.
- **KPI:** predicate `meta:tech_risk`, new default KPI `tech_risk_pct` (applications with level *High*). `eol_risk_pct` is renamed to *Applications at end of life*, so that both can be told apart. Its key stays.
- **Heatmap:** *Technology risk* as a metric in the capability map.
- **MCP:** read tool `get_technology_risks`.

### 7.1 Security

- Downloads only over HTTPS from fixed host names, with timeout, size limit and without following redirects to other hosts. `HTTPS_PROXY` is supported.
- Texts and links from the catalog are treated as untrusted and shown as text. Only `https` links are allowed.
- Uploads have a size limit and the same checks as downloads.

---

## 8. UI

- **Technologies** (`/technologies`) in the sidebar group *Workspace* with the tabs:
  - *Overview:* applications per level, support that ends in the next 24 months by quarter, most affected domains and capabilities
  - *Technologies:* table with versions, support dates and usage
  - *Unassigned:* list with suggestions and bulk assignment
- **Fact Sheet:** level with cause and date in the header area. The BOM tab shows product, support end and level per entry.
- **Admin → Data → Technology sources:** switch, last update, upload, limits.
- Levels are always shown with text, not only by color. All texts in DE and EN.

---

## 9. Implementation Steps

**Stage 1**

1. Verify format and license of the source. ADR: external data sources and outbound connections.
2. Migration, catalog, own entries, both stores.
3. Download, upload and safeguards.
4. Matching and assignments.
5. Risk calculation, roll-up, acceptance, daily run.
6. Filter, column, KPI, heatmap, MCP.
7. UI, guides including network access for operators, changelog.

**Stage 2**

8. Clarify license and limits of OSV, then query or local copy, findings and UI.

---

## 10. Acceptance Criteria

- An application whose child component uses a runtime without security support has the level *High*, and the Fact Sheet names component, product, version and date.
- If an application runs on an IT component with a database whose support ends in six months, it has the level *Medium*.
- `1.10` is not assigned to cycle `1.1`.
- An entry without a match never counts as *Low*.
- After assigning an unknown entry, all assets with the same entry are recalculated, also after a new SBOM import.
- The level changes on the day of the support end without a change of data.
- With sources switched off, PanoptiCore opens no outbound connection. A test verifies this.
- A faulty or incomplete catalog does not change the existing one.
- Filter, column and KPI return the same number of affected applications.
- Recalculating 30,000 assets with 300,000 BOM entries takes less than five minutes and does not block requests.
- Role tests cover all new endpoints. Unit, integration and frontend checks pass.

---

## 11. Deviations in the Implementation

- Catalog, matching and calculation are in one package `internal/tech`.
- Package URLs and aliases are columns of `tech_products` instead of a separate table. `tech_settings` holds the period for *Medium*.
- The daily run recalculates all assets, because this takes only seconds. `next_change_on` is stored for information only.
- Additional endpoints: `GET /technologies/overview`, `GET /technologies/catalog` and `GET /components/{id}/technology`.
- Stage 2 queries OSV with names and versions. A local copy of the data is not included.
