# PanoptiCore — Architecture Overview

PanoptiCore is an Enterprise Architecture Management (EAM) platform inspired by Ardoq and SAP LeanIX, implementing the **Schwarz Architecture Runtime Model (ARM)** and **Capability-Based Planning** with native **Model Context Protocol (MCP)** support.

## High-Level System Architecture

```text
+----------------------------------+        +----------------------------------------+
|  Frontend (frontend/)            |        |  External AI Agents / MCP Clients      |
|  Vue 3 + TS (strict) + Pinia     |        +-------------------+--------------------+
|  Harbor UI components (H*)       |                            | Streamable HTTP / SSE
|  Vue Flow + elkjs (ARM Diagrams) |                            | (/mcp)
+----------------+-----------------+                            v
                 | HTTPS / JSON (/api/v1)        +--------------+---------------------+
                 +------------------------------>|  Backend (backend/)                |
                                                 |  Go (SchwarzIT/go-template)        |
                                                 |  - Auth Abstraction (Local -> OIDC)|
                                                 |  - EAM / ARM Graph & Versioning    |
                                                 |  - Auto ARM Diagram Extractor      |
                                                 |  - Native MCP Server               |
                                                 +--------------+---------------------+
                                                                | pgxpool
                                                                v
                                                 +--------------+---------------------+
                                                 |  PostgreSQL 16                     |
                                                 |  - Typed Nodes & Directed Edges    |
                                                 |  - Append-only Version Snapshots   |
                                                 |  - tsvector Full-Text Search (GIN) |
                                                 +------------------------------------+
```

## Architecture Decision Records (ADRs)

| ADR | Title | Status |
| :--- | :--- | :--- |
| [ADR-0001](./adr/0001-monorepo-and-scaffolding.md) | Monorepo Layout & Template Scaffolding (`go-template`, `vue-blueprint`, `sit-onyx`) | Accepted |
| [ADR-0002](./adr/0002-eam-arm-metamodel-and-versioning.md) | Canonical EAM + Schwarz ARM Meta-Model & 3-Layer Versioning Schema | Accepted |
| [ADR-0003](./adr/0003-auth-abstraction-local-to-idp.md) | Swappable Auth Abstraction (Lean Local JWT to Company IdP OIDC/SIAM) | Accepted |
| [ADR-0004](./adr/0004-native-mcp-server.md) | Native MCP Server Support in the Go Backend | Accepted |
| [ADR-0005](./adr/0005-graph-visualization-vue-flow.md) | Graph Visualization with Vue Flow, `elkjs`, and Onyx Design Tokens | Accepted |
| [ADR-0006](./adr/0006-harbor-vue-components-replace-onyx.md) | Own Harbor Vue Components Replace the Onyx Design System | Accepted |
| [ADR-0007](./adr/0007-employees-outside-the-fact-sheet-model.md) | Employees Are Stored Outside the Fact Sheet Model | Accepted |
| [ADR-0008](./adr/0008-external-data-sources.md) | External Data Sources Are Optional and Only the Backend Reads Them | Accepted |
| [ADR-0009](./adr/0009-shared-rows-and-email-outbox.md) | Shared Row Store and Email Outbox | Accepted |
| [ADR-0010](./adr/0010-planned-changes-and-landscape.md) | The Future Landscape Is Calculated, Not Stored | Accepted |

## Technical & Functional Specifications

| Spec | Title |
| :--- | :--- |
| [SPEC-0001](./spec/0001-arm-diagram-auto-generation.md) | Automatic generation and layout of ARM Diagrams for Products and Domains |
| [SPEC-0002](./spec/0002-hierarchical-capability-maps.md) | Configurable Capability Levels (`L1..LX`), full `Capability -> Product -> App -> Component -> MicroComponent` chain, Heatmaps, and Responsibility Views |
| [SPEC-0003](./spec/0003-custom-attributes.md) | Admin-configurable typed custom attributes (`select`, `radio`, `checkbox`, `text`, etc.) with per-element `is_required` assignments |
| [SPEC-0004](./spec/0004-element-types-and-attribute-sets.md) | Mandatory per-level Element Types (e.g. `Application -> Platform`) and reusable Attribute Sets attached to base or subtypes |
| [SPEC-0005](./spec/0005-entity-relation-assignment-ui.md) | Bidirectional smart-label relation picker, inline Quick-Create, expandable metadata, and strict meta-model/duplicate validation |
| [SPEC-0006](./spec/0006-left-sidebar-navigation.md) | Vertical Onyx left sidebar (`navBarAlignment="left"`), duotone SVG menu icons, and dynamic app version badge |
| [SPEC-0007](./spec/0007-advanced-inventory-filters.md) | Visual boolean (`AND`/`OR`) rule builder for fixed fields & custom attributes, URL sharing, saved presets, and API/MCP query engine |
| [SPEC-0008](./spec/0008-authentication-and-session-handling.md) | Central `401` single-flight silent token refresh, automatic `/login` redirect on session expiry, and safe return-URL restoration |
| [SPEC-0009](./spec/0009-generic-public-rest-api.md) | Contract-first OpenAPI 3.1, M2M PATs, canonical resources (`?include=...`), `PATCH`, bulk upserts, RFC 9457 errors, and anti-BFF governance |
| [SPEC-0010](./spec/0010-data-driven-eam-kpis.md) | Declarative EAM KPIs (`ratio_pct`, `count`, `number_agg`), `meta:` governance predicates, scoped target values/thresholds, historical trend snapshots, REST/MCP & Onyx Scorecard |
| [SPEC-0011](./spec/0011-inventory-list-tree-and-columns.md) | Inventory flat list & lazy-loaded hierarchy tree toggle, server-side sorting across all columns, >30k artifact paging, and Admin/User configurable columns |
| [SPEC-0012](./spec/0012-component-bill-of-materials.md) | Component Software Bill of Materials (SBOM), CycloneDX/SPDX JSON import, hierarchy rollup, and SemVer-aware cross-inventory BOM filtering |
| [SPEC-0013](./spec/0013-high-performance-scaling-architecture.md) | High-performance scaling architecture (>10k users, 200 concurrent VUs, >30k artifacts): SQL pushdown, closure table, Keyset/Infinite Scroll, Redis/Memory cache, K8s/PgBouncer, async jobs & `k6` load tests |
| [SPEC-0014](./spec/0014-admin-csv-import-wizard.md) | 4-phase Admin CSV Import Wizard (Upload, Column Mapping, Value Mapping, Dry-Run & Import) with Capability Map Wide & Parent-Ref hierarchy support and reusable templates |
| [SPEC-0015](./spec/0015-quality-security-and-testing-hardening.md) | Quality, Security & Test Coverage Hardening: production secret guards, `MaxBytesReader`, login rate limiting, security headers, modularization, and >75% test coverage |
| [SPEC-0016](./spec/0016-admin-ui-ergonomics-and-level-reordering.md) | Admin UI Ergonomics: atomic drag-and-drop & up/down Capability Level reordering and consistent `OnyxIconButton` row actions across all Admin masks |
| [SPEC-0017](./spec/0017-architecture-decision-records.md) | Architecture Decision Records (ADRs): immutable core fields (`context`, `decision`, metadata), admin-configurable ADR types, asset rollup, REST/MCP tools, and unified OpenCode/Claude Code skill |
| [SPEC-0018](./spec/0018-quality-seal-and-asset-ownership.md) | Quality Seal & Asset Ownership: first-class `owner_user_id` with user search, periodic Quality Seal confirmation for `Application` and above, per-asset Admin intervals, inventory filtering, and 14-day email reminders |
| [SPEC-0019](./spec/0019-linux-server-ops-scripts.md) | Linux Server Operations Scripts: Bash scripts (`install.sh`, `update.sh`, `backup.sh`, `restore.sh`) for Docker Compose + Git deployment, PostgreSQL/config backups with SHA-256 verification & retention, and health-checked updates |
| [SPEC-0020](./spec/0020-operator-and-user-documentation.md) | Operator & User Documentation: English VitePress portal in Harbor Mint design hosted on GitHub Pages, covering End-User, Admin, Operator (Docker Compose, Kubernetes, Cloud Foundry), and REST/MCP Integration guides |
| [SPEC-0021](./spec/0021-harbor-ui-consistency.md) | Harbor UI Consistency & Usability: shared `harbor-ui.css` layer and `pc-*` primitives, PageHeader, single-row toolbars, dialogs for create/edit, confirmed deletes, Admin settings navigation, complete DE/EN i18n |
| [SPEC-0022](./spec/0022-harbor-vue-component-library.md) | Harbor Vue Component Library & Onyx Removal: own `H*` components modeled on StockHarbor, Harbor tokens and local icons, migration of all views, removal of `sit-onyx` |
| [SPEC-0023](./spec/0023-local-user-management.md) | Local User Management & Roles: four roles, one-time passwords, deactivation with immediate effect, role-aware UI |
| [SPEC-0024](./spec/0024-teams-employees-and-org-chart.md) | Teams, Employees & Organization Chart: employees with tags and locations, team membership and lead, line and product organization charts with filters, CSV import and bulk API |
| [SPEC-0025](./spec/0025-roadmap-and-scenarios.md) | Roadmap, Initiatives & Scenarios: lifecycle dates, planned changes with successors, timeline, landscape at a date, comparison and approval of scenarios |
| [SPEC-0026](./spec/0026-technology-risk.md) | Technology Risk & End of Support: catalog of support dates, matching with BOM entries, risk levels with roll-up, optional vulnerability data |
| [SPEC-0027](./spec/0027-surveys-and-tasks.md) | Surveys & Tasks: task list per user, surveys that write answers to Fact Sheets, daily email summary |
| [SPEC-0028](./spec/0028-single-sign-on.md) | Single Sign-On with OpenID Connect (approved, not yet implemented): company sign-in, accounts at first sign-in, roles from IdP groups, emergency access, IdP tokens for machines and MCP |

## Integration & Developer Guides

| Document | Description |
| :--- | :--- |
| [Documentation Portal (VitePress)](./docs/index.md) | Full English User, Admin, Operator (Docker Compose, K8s, Cloud Foundry), and Integration documentation built with VitePress in Harbor Mint design |
| [Native MCP Server Guide](./docs/mcp.md) | Available MCP resources, URI templates, 8 EAM/ARM tools, RBAC rules, and OpenCode / `curl` usage examples |
