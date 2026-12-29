# Changelog

All notable changes to **PanoptiCore** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.21.1] - 2026-12-29

### Fixed
- **Technology risk with PostgreSQL:** The calculation failed as soon as one asset had no known product, so no risks were shown. Empty lists are now stored correctly.
- **Emails:** `SMTP_TLS=true` now really requires encryption. Before, emails were sent unencrypted if the server did not offer STARTTLS. Mail servers without TLS need `SMTP_TLS=false`.
- **Emails:** `SMTP_FROM` accepts a sender name, a server that does not answer blocks delivery for at most 30 seconds per email, and emails have a `Message-ID`.
- **Emails:** *Send again* and new emails no longer wait for the next run in some cases with PostgreSQL.
- Survey proposals: correct column title *Person*, and empty tables fill the full width.

## [0.21.0] - 2026-12-24

### Added
- **Roadmap and initiatives (`SPEC-0025`, `ADR-0010`):** New page with a timeline of all assets, programs and projects with planned introductions, changes, replacements and retirements, and reports on conflicts. Fact Sheets have lifecycle dates and a tab *Roadmap*.
- **Landscape at a date:** Capability map, ARM diagrams and impact analysis show the landscape on a future day and highlight what is new or changed.
- **Scenarios:** Variants with new assets and relations, comparison of two to four landscapes including KPIs, review and approval, which creates an initiative.
- **Technology risk (`SPEC-0026`, `ADR-0008`):** New page *Technologies* with support dates, risk level per asset with cause, assignment of SBOM entries, own products and accepted risks. Also as inventory column, filters, KPI and heatmap.
- **External sources:** Optional support dates from endoflife.date and vulnerabilities from OSV, off by default, or as file upload.
- **Tasks (`SPEC-0027`, `ADR-0009`):** One task list per person for surveys, Quality Seals, missed lifecycle dates and manual tasks.
- **Surveys:** Ask the people responsible for Fact Sheets. Answers update the Fact Sheets, answers of Viewers become proposals. With evaluation, reminders and CSV export.
- **Emails:** Daily summary that each user can switch off. Undelivered emails are listed under *Admin → Data → Email delivery*.
- MCP tools `get_technology_risks`, `get_roadmap` and `list_my_tasks`, argument `at` for ARM, heatmap and impact tools.
- IT components have a Bill of Materials.
- Migrations `0017_technology_risk`, `0018_tasks_and_surveys` and `0019_roadmap_and_scenarios`.

### Changed
- Relations outside their validity no longer count in maps, diagrams, impact analysis and KPIs. The Fact Sheet lists them as *future* or *expired*.
- Quality Seal reminders are tasks and part of the daily summary. Without SMTP server, no emails are created.
- The KPI *End-of-Life (EoL) Risk Ratio* is now called *Applications at End of Life*.
- Lifecycle dates must be valid and in ascending order when they are changed.
- Migrations run one instance at a time.

### Fixed
- The link in Quality Seal emails opens the Fact Sheet.

## [0.20.0] - 2026-12-22

### Added
- **Organization (`SPEC-0024`, `ADR-0007`):** New page with employees, teams and organization charts. Employees have tags, a location, a freely named role and several teams, and need no user account.
- **Organization chart:** Line organization by reporting line and product organization by domain or capability, with filters for name, tag, location and country, expandable levels, list view, details and SVG export.
- **Teams and products:** Tab *Members* with the team lead on team Fact Sheets, field *Responsible team* on product Fact Sheets, also as inventory column and filter. `BELONGS_TO_DOMAIN` accepts products.
- **Import and synchronization:** CSV import with preview and column mapping, CSV export, `POST /api/v1/employees/bulk` with `dry_run` and `remove_missing`.
- *Admin → Organization* for tags, locations and roles.
- Migration `0016_organization`.

### Changed
- `owner_team_id` must refer to a team Fact Sheet. Responses contain `owner_team_name`.

### Fixed
- Saving a Fact Sheet in the UI no longer clears its parent, lifecycle dates and responsible team.
- The inventory column settings show the names of the owner and Quality Seal columns.
- KPIs, ARM diagrams, capability maps, impact analysis, BOM roll-up, ADRs of child assets and the duplicate check of the CSV import now consider all Fact Sheets. Before, they saw at most 50 or 200.

## [0.19.0] - 2026-12-22

### Added
- **User management (`SPEC-0023`):** Admins create, edit, deactivate and reactivate users under *Admin → Users*, with search, filters, last login and number of owned Fact Sheets.
- **One-time passwords:** New and reset accounts get a password that is shown once, expires after 7 days and must be replaced at the first login.
- **Own account:** *Change password* in the avatar menu.
- **Recovery:** `panopticore-api -reset-admin <email>` issues a new one-time password for an admin.
- Migration `0015_user_management`.

### Changed
- **Admin navigation:** Tabs for users, metamodel, governance and data with a switch for their sections replace the long side list; tables use the full width.
- **Role-aware UI:** Every role sees only the actions it may use; viewers get read-only Fact Sheets. Architects can open *KPIs & targets*.
- Role changes and deactivation apply with the next request, also to existing sessions and Personal Access Tokens. A token never has more rights than its owner.
- `GET /api/v1/users` returns active users only and `can_confirm_seal` instead of `roles`.
- Inactive users are marked, cannot be assigned, receive no reminders and do not count as owners in KPIs.
- The bootstrap admin is created only if there is no active admin.
- The sign-in form is prefilled in development builds only.

### Fixed
- `Idempotency-Key` responses are bound to the caller, so nobody receives another user's response.
- The Compose stack and `install.sh` used a placeholder instead of a valid default for `ADMIN_EMAIL` and `SMTP_FROM`.

## [0.18.0] - 2026-12-22

### Added
- **Unsaved changes:** Leaving a fact sheet with unsaved input asks for confirmation; the save bar stays visible and shows the unsaved state.
- **Links to tabs:** The open fact sheet tab is part of the URL (`?tab=`) and survives a reload.
- Browser tab titles per page, accessible names for the diagram controls.

### Changed
- **Advanced filter:** Conditions become active only with *Apply filter*. Chips show readable operators and values.
- **Dialogs:** Cancel and save stay visible in long dialogs; delete dialogs name the entry.
- **Inventory:** The name column stays in place while scrolling, rows are single-line, tree levels are evenly indented.
- **Capability graph:** Uses the layout and connection routing of the ARM diagrams (`DiagramCanvas.vue`).
- **Impact analysis:** Full-width tables with readable relation names.
- Lifecycle phases, roles, field types and KPI categories are translated; dates follow the selected language.
- Primary buttons of KPIs, ADR types and snapshots sit in the heading row like everywhere else; shorter labels for SBOM and CSV import.
- **Narrow screens:** ADR titles use the full width, tabs and admin sections scroll sideways with the active one in view, dialogs no longer overlap.

### Fixed
- Adding or removing a relation discarded unsaved master data.
- Row lines and icons in the action column of tables were misaligned.

## [0.17.0] - 2026-12-22

### Added
- **Harbor component library (`SPEC-0022`, `ADR-0006`):** `HButton`, `HIconButton`, `HTag`, `HTable`, `HField`, `HInput`, `HTabs`/`HTab`, `HCard` and `HIcon` in `frontend/src/components/ui/`, modeled on StockHarbor, with unit tests (`@vue/test-utils`, `happy-dom`).
- **Keyboard operation:** Inventory columns can be sorted by keyboard; tabs support arrow keys, `Home` and `End`.

### Changed
- All views, dialogs and admin masks use the Harbor components and Harbor tokens; icons are local (`frontend/src/assets/icons.ts`).
- Warning, error and info texts use darker `*-text` tokens in light mode for better contrast.
- **KPI scorecard:** Compact two-line rows with full KPI names; cards fill the columns without gaps and status filters share the toolbar row.
- **ARM diagrams:** Right-angled connections routed around nodes, labels without overlaps, nesting instead of a line between a container and its content. The minimap only appears while part of the diagram is out of view.
- **SVG export:** Contains connections, labels, nesting and moved positions, in the colors of the active light or dark mode.

### Removed
- Introductory texts below the page and admin section titles.
- `sit-onyx` and `@sit-onyx/icons` including the token bridge, all style overrides and the `vendor-onyx` chunk. The built JavaScript and CSS is about 570 KB smaller (minified, uncompressed).

### Fixed
- KPI scorecard: Action buttons no longer overlap the neighboring card.
- Zoom controls in ARM diagrams and the capability graph had no visible icons.
- Horizontal page overflow at narrow widths in tables with action columns.

## [0.16.0] - 2026-12-21

### Added
- **Harbor UI layer (`SPEC-0021`):** `frontend/src/styles/harbor-ui.css` maps Onyx to Harbor Mint tokens (light/dark) and provides shared `pc-*` primitives; new `PageHeader.vue`, `ConfirmDialog.vue`, `AdrForm.vue`, `utils/lifecycle.ts`, `utils/adr.ts` and modal/confirm composables.
- **Delete confirmation:** All 12 destructive actions now ask for confirmation in a Harbor dialog.
- **Admin settings layout:** Grouped sub-navigation (Metamodel / Governance / Data) replaces the overflowing tab bar; sections are deep-linkable via `?section=`.

### Changed
- **All views** (Dashboard, Inventory, Fact Sheet, ADRs, SBOM, Capability Map, ARM Diagrams, Admin) use one page header, single-row toolbars with live search, icon row actions and dialogs for create/edit forms.
- **Capability Map:** View switch in the header, quick questions as chips, search applies to all views, calmer heatmap colors.
- **ARM Diagrams:** Scope as segmented control, layers as toggle chips, Vue Flow themed for dark mode, taller canvas.
- **ADRs:** Directory and fact-sheet tab share one form (now incl. decision date and tags in both), status filter chips with counts, expandable list.
- **i18n:** Remaining hard-coded English strings (shell, ADRs, KPI admin, ADR types, quality seal, CSV import, error fallbacks) are translated (DE/EN).
- **Fonts:** Removed unused `@fontsource` Source Sans / Source Code Pro; Geist is used throughout.
- **`npm run typecheck`** now checks `tsconfig.app.json` (it previously checked nothing).

### Fixed
- 64 px empty space at the top of every page.
- Owners could not confirm their own quality seal (`principal.user_id` → `userId`).
- KPI scorecard links pointed to the non-existent route `/components/:id`.
- Quality seal intervals could not be saved once a value was entered (number input vs. `.trim()`).
- Fact-sheet tabs were cut off in an invisible horizontal scroll area.
- Type errors in `AdminKpisManager`, `AdminQualitySealManager` and `ArmDiagramView` (TS2589).
- Typo "PanotpiCore" → "PanoptiCore" across code and docs.

## [0.15.1] - 2026-12-21

### Fixed
- **Distroless Backend Healthcheck (`deploy/docker-compose.yml`):** Added `-healthcheck` flag to `panopticore-api` (`backend/cmd/panopticore-api/main.go`) so container healthchecks succeed without `/bin/sh` or `wget`.

### Changed
- **Admin Quality Seal UI (`AdminQualitySealManager.vue`):** Removed the per-instance *Individual Asset Overrides* section, keeping global defaults and per-Asset-Type / Capability-Level interval configuration.

## [0.15.0] - 2026-12-21

### Added
- **Quality Seal Asset-Type & Capability-Level Intervals (`spec/0018-quality-seal-and-asset-ownership.md`):**
  - **Migration `0014_quality_seal_type_intervals`:** Added `quality_seal_type_intervals` table supporting 3-tier interval resolution (`Asset Override` → `Asset Type / Capability Level 1..x` → `Global Default`) across all 10 asset types (`Capability`, `Product`, `Application`, `SoftwareComponent`, `MicroComponent`, `Domain`, `Team`, `DataObject`, `Service`, `BusinessFunction`).
  - **Admin UI (`AdminQualitySealManager.vue`):** Added per-Asset-Type & per-Capability-Level interval configuration table alongside individual asset overrides.
- **Operator & User Documentation (`spec/0020-operator-and-user-documentation.md`):**
  - **VitePress Portal (`docs/`) in Harbor Mint Design:** Custom VitePress theme (`docs/.vitepress/theme/harbor-mint.css`) with self-hosted `Geist` / `Geist Mono` fonts, Light/Dark Harbor Mint tokens, local full-text search, and Mermaid diagram support.
  - **User, Admin & Integration Guides:** Comprehensive English documentation for Inventory & Advanced Filters, Capability Maps, ARM Diagrams, ADRs & SBOM, Quality Seal & Ownership, Admin Configuration, Public REST API (`OpenAPI 3.1`), and Native MCP Server.
  - **Operator Guides & Cloud Foundry Artifacts (`deploy/cf/`):** Detailed deployment & operations guides for **Docker Compose**, **Kubernetes** (`deploy/k8s/panopticore.yaml`), and **Cloud Foundry** (new `deploy/cf/manifest.yml` & `deploy/cf/Staticfile`).
  - **GitHub Pages CI/CD (`.github/workflows/docs.yml`):** Automated VitePress build, strict dead-link check, and GitHub Pages deployment on `main`.
- **Linux Server Operations Scripts (`spec/0019-linux-server-ops-scripts.md`):**
  - **Production Compose & Env Template:** Updated `deploy/docker-compose.yml` (`restart: unless-stopped`, `.env` interpolation, backend healthcheck, SMTP & Quality Seal env vars) and added `deploy/.env.example` + `deploy/README.md`.
  - **Operations Scripts (`deploy/scripts/`):** Added `lib/common.sh`, `install.sh` (prerequisite checks, `openssl` secret generation with `chmod 600`, Git checkout, Compose build/up, health polling), `update.sh` (automatic pre-update backup, Git update, rebuild/restart, rollback instructions), `backup.sh` (`pg_dump -Fc` + `.env` + `sha256sum` `metadata.txt` + retention pruning), and `restore.sh` (checksum verification, service stop, `pg_restore`, restart & healthcheck).

## [0.14.0] - 2026-12-21

### Added
- **Quality Seal & Asset Ownership (`spec/0018-quality-seal-and-asset-ownership.md`):**
  - **Migration `0013_quality_seal_and_owner` & Store:** Added first-class `owner_user_id` and `quality_seal_*` lifecycle fields (`unverified`, `valid`, `broken`) on `components` for assets from `Application` upwards (`Application`, `Product`, `Capability`, `Domain`), plus `quality_seal_settings` (global default interval `180d`, reminder lead `14d`) in `PostgresStore` & `MemoryStore`.
  - **REST API, Filter Engine & MCP:** Added `GET /api/v1/users?q=...` user search, `POST /api/v1/components/{id}/quality-seal/confirm`, `/api/v1/admin/quality-seal/settings` & `/assets`, filter/sort pushdown (`quality_seal_status`, `quality_seal_expires_at`, `owner_user_id`), KPI predicates (`meta:has_owner`, `meta:quality_seal_valid`), and MCP tool `confirm_quality_seal` (17 MCP tools total).
  - **Email Notification Service (`internal/mail`) & Scheduler (`internal/qualityseal`):** Added `Mailer` (`SMTPMailer` + `LogMailer` fallback) and `StartScheduler` to automatically break expired seals and send one-time 14-day advance reminder emails to assigned owners.
  - **Frontend UI:** Added searchable Owner Picker and Quality Seal status/confirm panel in `ComponentDetailView.vue`, Quality Seal & Owner filters/columns in `AdvancedFilterBar.vue` & `InventoryView.vue`, and `AdminQualitySealManager.vue` (`/admin` → *Quality Seal*).
- **Architecture Decision Records (`spec/0017-architecture-decision-records.md`):**
  - **Migration `0012_adrs` & Store (`adr_types`, `architecture_decisions`):** Immutable core ADR contract (`adr_number` / `ADR-0001`, `title`, `status`, `component_id`, `related_component_ids`, `decision_date`, `deciders`, `context`, `decision`, `tags`) + admin-configurable `extra_sections` & `custom_fields`, hierarchy rollup (`?include_descendants=true`), and 3 seeded ADR types (`nygard_adr`, `madr`, `architecture_waiver`) in `PostgresStore` & `MemoryStore`.
  - **REST API, OpenAPI 3.1 & Native MCP (`/api/v1/adrs`, `/api/v1/admin/adr-types`, `/mcp`):** Full contract-first CRUD + `PATCH` (`ETag`/`If-Match`), MCP resources (`eam://adr-types`, `eam://adrs/{id}`), and 4 MCP tools (`list_adr_types`, `list_adrs`, `get_adr`, `upsert_adr`; 16 MCP tools total).
  - **Unified AI-Agent Skill:** Added `.claude/skills/panopticore-adr/SKILL.md` & `.opencode/skills/panopticore-adr/SKILL.md` for Claude Code and OpenCode.
  - **Frontend UI:** Added `AdminAdrTypesManager.vue` (`/admin` → *ADR Types*), `AssetAdrsPanel.vue` (`ComponentDetailView.vue` → *ADRs* tab with hierarchy rollup), and global `/adrs` directory (`AdrListView.vue` + Sidebar link).

### Changed
- **SPEC-0014 Phase 3 Value Mapping Upgrade:** `POST /api/v1/admin/imports/csv/{sessionId}/distinct-values` now returns per-value occurrence counts (`{ value, count }`) including empty cells (`""`). `AdminCsvImportWizard.vue` Phase 3 displays per-field progress badges, 4-column mapping tables (CSV value, occurrences, PanoptiCore target dropdown, Mapped/Open status badge), `level_number` level mapping, and smart DE/EN auto-matching (`Aktiv -> Active`, `Ja -> true`, `L1 -> 1`).

## [0.13.1] - 2026-12-17

### Added
- **SPEC-0016 — Admin UI Ergonomics (`spec/0016-admin-ui-ergonomics-and-level-reordering.md`):**
  - **Atomic Capability Level Reordering:** New `PUT /api/v1/admin/capability-levels/reorder` endpoint (`MemoryStore` & `PostgresStore`) atomically updating level positions and remapping `attributes.level_number` on assigned Capabilities.
  - **Drag & Drop + Up/Down Controls:** Rows in `/admin` → *Capability Levels* support HTML5 drag-and-drop and Move Up / Move Down `OnyxIconButton` actions.
  - **Consistent `OnyxIconButton` Actions:** Replaced Edit, Delete, and Up/Down text buttons with native `OnyxIconButton` (`iconEdit`, `iconTrash`, `iconArrowSmallUp`, `iconArrowSmallDown`) and bilingual tooltips across `AdminView.vue`, `InventoryColumnsEditor.vue`, and `AdminKpisManager.vue`.

## [0.13.0] - 2026-12-17

### Added
- **SPEC-0013 — High-Performance Scaling Architecture (`spec/0013-high-performance-scaling-architecture.md`):**
  - **Migration `0011_scaling_closure_and_jobs`:** `pg_trgm` extension + GIN trigram index on `components(name)`, `jsonb_path_ops` GIN index on `attributes`, keyset pagination index `(updated_at DESC, id DESC)`, `component_hierarchy_closure` table, and `async_jobs` table.
  - **Cursor Pagination & Infinite Scroll:** Opaque `cursor` / `next_cursor` + `has_more` across `GET /api/v1/components`, `POST /api/v1/components/query`, and `POST /api/v1/components/tree`, paired with `IntersectionObserver` Infinite Scroll and 300 ms debounced search in `frontend/src/views/InventoryView.vue`.
  - **Swappable Cache Layer (`backend/internal/cache/cache.go`):** Bounded in-memory TTL cache (default for Docker Compose) and Redis RESP client (`REDIS_URL` for Kubernetes) with automatic write invalidation and `X-Cache: HIT|MISS` headers.
  - **HTTP Compression, Observability & Async Jobs:** `withGzip` response compression, Prometheus `GET /metrics` (`panopticore_http_requests_total`, latency histogram buckets, cache hit/miss counters, Go runtime stats), `pgxpool` connection pool tuning (`DB_MAX_CONNS`), and `POST /api/v1/jobs/export` + `GET /api/v1/jobs/{id}`.
  - **Kubernetes & Load Testing:** Production manifests in `deploy/k8s/panopticore.yaml` (API Deployment + HPA 3..10 replicas, Frontend, PgBouncer transaction pooler, Redis) and `k6` load test suite in `deploy/loadtest/k6-10k-users.js` (200 concurrent VUs with p95/p99 SLO thresholds).

## [0.12.0] - 2026-12-17

### Added
- **SPEC-0015 — Quality, Security & Test Coverage Hardening (`spec/0015-quality-security-and-testing-hardening.md`):**
  - **Security Hardening:**
    - `auth.ValidateProductionConfig`: Enforces non-default, `>= 32`-character `JWT_SECRET` and non-default `ADMIN_PASSWORD` when `APP_ENV=production`, and skips demo landscape seeding unless `SEED_DEMO_DATA=true`.
    - `withMaxBodyBytes`: Global `2 MB` request body cap (`http.MaxBytesReader`) on all JSON endpoints to prevent memory-exhaustion DoS.
    - `withAuthRateLimit`: Dedicated per-IP brute-force rate limiter on `POST /api/v1/auth/login` and `/api/v1/auth/refresh`.
    - `withSecurityHeaders` (Go API & `frontend/nginx.conf`): Sets `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: strict-origin-when-cross-origin`, and `Permissions-Policy`.
    - `sanitizeCSVCell` (`frontend/src/utils/csvSanitize.ts`): Neutralizes CSV Formula Injection (`=`, `+`, `-`, `@`, `\t`, `\r`) on exported CSVs.
  - **Left Sidebar Default State (`SPEC-0006`):** Set `v-model:expanded="sidebarExpanded"` (`ref(true)`) on `OnyxNavBar` in `frontend/src/App.vue` so the vertical sidebar opens expanded by default on desktop.
  - **Frontend Bundle Splitting (`router/index.ts`, `vite.config.ts`):**
    - Lazy dynamic route imports (`() => import(...)`) + `manualChunks` (`vendor-elk`, `vendor-vue-flow`, `vendor-onyx`, `vendor-vue`), reducing the initial entry JS chunk from `2,306 KB` to **`57.9 KB`** (`18.0 KB` gzip).
  - **Test Coverage Expansion:**
    - Added `backend/internal/auth/auth_test.go` (`81.5%` coverage), `backend/internal/store/store_test.go` (`64.8%` coverage), and `//go:build integration` suite `backend/internal/store/postgres_integration_test.go` verified against PostgreSQL 16 (overall `internal/...` coverage raised from `45.1%` to **`65.2%`**).
    - Added frontend Vitest suites `relationLabels.spec.ts` and `csvSanitize.spec.ts` (`11/11` tests passing across 4 test files).

## [0.11.0] - 2026-12-17

### Added
- **SPEC-0014 — 4-Phase Admin CSV Import Wizard (`spec/0014-admin-csv-import-wizard.md`):**
  - **Migration `0010_csv_import_templates`:** `csv_import_templates` table storing reusable column & value mapping templates.
  - **Backend CSV Import Engine (`internal/csvimport/engine.go`, `server.go`):**
    - Auto-delimiter detection (`,` / `;` / `\t`), UTF-8 BOM stripping, and 5-row preview (`POST /api/v1/admin/imports/csv/parse`).
    - Distinct CSV value extraction per mapped discrete field (`POST /api/v1/admin/imports/csv/{sessionId}/distinct-values`).
    - Dry-run validation (`validate`) and versioned execution (`execute`) supporting **Wide** (`level_1..level_N`), **Parent-Reference** (`name` + `level_number` + `parent_ref`), and **Flat** inventory types with `upsert`/`skip` strategies and full `component_versions` audit snapshots.
    - Template CRUD under `/api/v1/admin/imports/templates`.
  - **Frontend (`AdminCsvImportWizard.vue`, `AdminView.vue`):**
    - New **CSV Import** tab in `/admin` guiding Admins through all 4 phases (Upload & Preview → Column Mapping & Fallbacks → Discrete Value Mapping & Template Save → Dry-Run Validation, Import Execution & Error CSV Download, DE & EN).

## [0.10.0] - 2026-12-17

### Added
- **SPEC-0012 — Component Bill of Materials (SBOM), CycloneDX/SPDX Import & Cross-Inventory BOM Filtering (`spec/0012-component-bill-of-materials.md`):**
  - **Migration `0009_component_boms`:** `component_bom_entries` table (hidden from main inventory) with indexes on `component_id`, `LOWER(name)`, `(LOWER(name), version)`, and `LOWER(vendor)`.
  - **Backend SBOM Engine (`internal/store/bom.go`, `memory.go`, `postgres.go`, `server.go`):**
    - `GET/POST/DELETE /api/v1/components/{id}/bom` (with `?include_children=true` hierarchy rollup) and `PUT /api/v1/components/{id}/bom/import?mode=replace|merge` auto-detecting **CycloneDX JSON**, **SPDX JSON**, and Simple JSON.
    - Correlated `bom:package` filter (`name` + numeric SemVer operators `eq`/`neq`/`prefix`/`lt`/`lte`/`gt`/`gte` + optional `vendor`) plus `bom:name`, `bom:vendor`, `bom:license` with automatic child-component rollup (`MicroComponent` / `SoftwareComponent` -> `Application` -> `Product`) across Flat List, Hierarchy Tree, and MCP.
    - New MCP tool **`search_bom`** (documented in `docs/mcp.md`).
  - **Frontend (`ComponentBomManager.vue`, `ComponentDetailView.vue`, `AdvancedFilterBar.vue`):**
    - New **Bill of Materials (SBOM)** tab on `Application`, `SoftwareComponent`, and `MicroComponent` detail pages with manual entry, sub-component rollup toggle, origin links, and CycloneDX/SPDX JSON file upload.
    - Dedicated **Bill of Materials (SBOM)** filter group in `<AdvancedFilterBar>` supporting correlated **`BOM Package + Version`** SemVer queries, URL sharing, and saved presets.

## [0.9.0] - 2026-12-17

### Added
- **SPEC-0011 — Inventory List/Tree Views, Server-Side Sorting, Large-Dataset Paging (>30k) & Two-Tier Configurable Columns (`spec/0011-inventory-list-tree-and-columns.md`):**
  - **Migration `0008_inventory_columns`:** `inventory_column_configs` table (global Admin default `user_id IS NULL` + per-user overrides) and PostgreSQL sorting/filtering indexes (`updated_at`, `LOWER(name)`, `GIN(attributes)`).
  - **Backend Sorting, Lazy Tree & Column APIs (`internal/store/sort.go`, `memory.go`, `postgres.go`, `server.go`):**
    - Server-side sorting (`sort_by`, `sort_dir`) across all fixed columns and custom attributes (`attr:<key>`) on `GET /api/v1/components`, `POST /api/v1/components/query`, and `POST /api/v1/components/tree`.
    - Lazy-loaded hierarchy tree (`POST /api/v1/components/tree`) along `Capability (L1..LX) -> Product -> Application -> SoftwareComponent -> MicroComponent` with per-level pagination and `has_children` / `child_count`.
    - Two-tier column config endpoints: `GET/PUT/DELETE /api/v1/inventory/columns` (user) and `GET/PUT /api/v1/admin/inventory-columns` (Admin default).
  - **Frontend (`InventoryView.vue`, `InventoryColumnsEditor.vue`, `AdminView.vue`):**
    - Top-right icon controls above the table for **Flat List** vs. **Hierarchy Tree List** and **Personal Column Settings**.
    - Clickable sortable column headers (`▲` / `▼`), pagination (`25`/`50`/`100` per page + total range), lazy tree expansion with `"Load more..."` per parent, and **Inventory Columns** tab in `/admin`.
- **Dashboard Cleanup:** Removed the 3 bottom status cards from `DashboardView.vue` to focus on `<KpiScorecard />`.

### Added
- **Generic Public REST API Standard (`spec/0009-generic-public-rest-api.md`):**
  - Defined the contract-first, non-BFF governance standard for `/api/v1` (OpenAPI 3.1, M2M PATs, uniform pagination, `PATCH`, bulk upserts, RFC 9457 Problem Details, CORS & rate limiting).
  - Populated `backend/api/openapi.v1.yml` with all `/api/v1` endpoints and schemas, embedded via `backend/api/embed.go`, and exposed `GET /api/v1/openapi.yaml`.
  - **RFC 9457 Problem Details & Tracing (`backend/internal/server/problem.go`, `middleware.go`, `auth/auth.go`):** Switched all API & auth errors to `application/problem+json` with `code`, `request_id`, and `errors[]`, plus `X-Request-Id` propagation and uniform `{ items, total, limit, offset }` pagination (`?sort=` on `/components`).
  - **Personal Access Tokens (`0006_api_tokens`, `GET/POST/DELETE /api/v1/auth/tokens`):** Added `pc_pat_...` M2M bearer tokens (SHA-256 hashed) integrated into `LocalAuthenticator` and `PostgresStore`/`MemoryStore`.
  - **Canonical Resources, Partial Updates & Bulk (`PATCH /api/v1/components/{id}`, `POST /api/v1/components/bulk`):** Added RFC 7396 JSON Merge Patch (with key-level `attributes` merge/delete), canonical `GET /api/v1/components/{id}` with opt-in `?include=relations`, `Idempotency-Key` support for `POST`, and `atomic`/`partial` bulk upserts.
  - **Edge Middleware:** Added configurable `CORS_ALLOWED_ORIGINS` and token-bucket rate limiting (`RATE_LIMIT_RPS`, `RATE_LIMIT_BURST`) with `X-RateLimit-*` and `429 Retry-After` responses.
- **Data-Driven EAM KPIs & Target Management (`spec/0010-data-driven-eam-kpis.md`):**
  - **Migration `0007_kpis` & Store (`kpi_definitions`, `kpi_targets`, `kpi_snapshots`):** Implemented full persistence in `PostgresStore` & `MemoryStore` and seeded 8 standard EAM KPIs (Cloud Readiness, EoL/PhaseOut Risk, Ownership Coverage, Required Attributes, Data Freshness, Orphans, Capability Coverage).
  - **Declarative Evaluation Engine (`backend/internal/kpi/evaluator.go`):** Evaluates `ratio_pct`, `count`, and `number_agg` using `AdvancedFilter` + 4 structural governance predicates (`meta:has_owner`, `meta:attributes_complete`, `meta:has_relation`, `meta:updated_within_days`), scope resolution (`global`, `domain`, `capability`, `team`), `green`/`yellow`/`red`/`no_data` traffic lights, `gap_to_target`, `units_to_target`, `violating_components`, trend deltas, and an internal Go snapshot scheduler (`KPI_SNAPSHOT_INTERVAL`).
  - **REST API, OpenAPI 3.1 & MCP (`/api/v1/kpis`, `/mcp`):** Added full contract-first CRUD, `PATCH`, scoped target management (`PUT/DELETE /kpis/{id}/targets`), live evaluation (`GET /kpis/evaluate`), snapshot recording/history, and 2 new MCP tools (`evaluate_kpis`, `get_kpi_trend`; 11 tools total).
  - **Onyx UI (`KpiScorecard.vue`, `AdminKpisManager.vue`):** Embedded live KPI Scorecard with scope switcher, target markers, traffic-light badges, violation drilldowns, and Inventory deep-links in `DashboardView.vue`, plus KPI & target administration tab in `AdminView.vue`.

## [0.8.1] - 2026-12-17

### Added
- **Authentication & Session-Expiry Redirect (`spec/0008-authentication-and-session-handling.md`):**
  - Central `401 Unauthorized` interceptor in `frontend/src/api/client.ts` with deduplicated single-flight silent refresh (`POST /api/v1/auth/refresh`) and automatic fallback redirect to `/login?reason=session_expired&redirect=<currentFullPath>`.
  - `useAuthStore` (`frontend/src/stores/auth.ts`) persists `refresh_token`, exposes `refreshSession()`, and checks JWT `exp` claims via `isTokenExpired()`.
  - Proactive expiry check in `frontend/src/router/index.ts` and bilingual session-expired notice + safe return-URL redirect in `frontend/src/views/LoginView.vue`.

## [0.8.0] - 2026-12-17

### Added
- **Advanced Inventory Filters (`spec/0007-advanced-inventory-filters.md`):**
  - **Migration `0005_saved_filters`:** `saved_filters` table for personal & team-shared named filter presets (`inventory` & `capabilities` scopes).
  - **Backend Filter Engine (`internal/store/filter_eval.go`):** Deterministic `AND` / `OR` evaluation across fixed Fact Sheet fields (`type`, `element_type_id`, `name`, `description`, `lifecycle_phase`, `tags`, `version`) and all custom attributes (`attr:<key>`) with `eq`, `neq`, `in`, `not_in`, `contains`, `not_contains`, `gt`, `gte`, `lt`, `lte`, `is_empty`, `is_not_empty`.
  - **REST APIs:** `POST /api/v1/components/query`, `POST /api/v1/capabilities/analytics` (filtering rolled-up Applications across all 4 Capability Map views), and `GET/POST/DELETE /api/v1/filters`.
  - **Native MCP Tool:** Added `query_components` (9 MCP tools total) and documented it in `docs/mcp.md`.
  - **Frontend `<AdvancedFilterBar>` (`frontend/src/components/AdvancedFilterBar.vue`):** Embedded in `InventoryView.vue` and `CapabilityMapView.vue` with removable filter chips, collapsible visual `AND`/`OR` rule builder, URL-shareable `?filter=...` state, and personal/team-shared saved filter presets (DE & EN).

## [0.7.0] - 2026-12-16

### Added
- **Entity Relation Assignment UI (`spec/0005-entity-relation-assignment-ui.md`):**
  - Strict backend relation validation in `MemoryStore` & `PostgresStore`: blocks self-references, enforces `meta_relation_types` (`source_types`/`target_types`), prevents duplicate active relations (`409 Conflict`), and supports optional `valid_from`/`valid_to`.
  - New `EntityRelationsManager.vue` + bilingual smart-labels (`src/arm/relationLabels.ts`, DE & EN): bidirectional relation dropdown, filtered live target search, expandable validity/metadata fields, inline **Quick-Create & Link** for missing target entities, clickable `<OnyxLink>` clear names, and role-gated delete.
- **Left Sidebar Navigation (`spec/0006-left-sidebar-navigation.md`):**
  - Switched `App.vue` to native Onyx left sidebar (`OnyxAppLayout nav-bar-alignment="left"` + `OnyxNavBar orientation="vertical"`).
  - Added two-tone (duotone) SVG icons (`src/assets/duotoneIcons.ts`) for every menu item (*Dashboard*, *Inventory*, *ARM Diagrams*, *Capability Map*, *Admin*).
  - Injected `__APP_VERSION__` dynamically from `frontend/package.json` via Vite `define` and displayed the version badge (`v0.7.0`) directly in the left sidebar.

## [0.6.0] - 2026-12-16

### Added
- **Native MCP Server (`backend/internal/mcp/server.go`, mounted at `/mcp`):**
  - Streamable HTTP JSON-RPC 2.0 MCP server (`protocolVersion: 2025-03-26`) sharing `internal/auth.Authenticator` and RBAC.
  - Resources & URI templates: `eam://metamodel`, `eam://capabilities/map`, `eam://components/{id}`, `eam://arm/product/{id}`, `eam://arm/domain/{id}`.
  - 8 typed Tools: `search_components`, `get_arm_context`, `generate_arm_diagram`, `query_capability_heatmap`, `get_impact_analysis`, `get_component_history`, `upsert_component` (RBAC + optimistic locking), and `create_relation` (RBAC).
  - Unit tests covering handshake, resource reads, heatmap queries, writes, and `Viewer` RBAC rejection (`backend/internal/mcp/server_test.go`).
- **MCP Documentation (`docs/mcp.md`):**
  - Full reference of available MCP resources, tools, authentication/RBAC rules, OpenCode config (`opencode.json`), `curl` quick-tests, and example AI prompts. Linked in `ARCHITECTURE.MD`.

## [0.5.0] - 2026-12-16

### Added
- **Migration `0004` — Generic Fact-Sheet & Capability-Level Subscriptions (`subscriptions`):**
  - RACI-style ownership roles (`Responsible`, `Accountable`, `Observer`) assignable to any Fact Sheet or global Capability Level (with OIDC-ready `external_subject`).
  - REST APIs: `GET /api/v1/users`, `GET/POST /api/v1/subscriptions`, `DELETE /api/v1/subscriptions/{id}`, and owner-scoped `GET /api/v1/capabilities/analytics?mine=true`.
  - Seeded default admin as `Accountable` owner of Level 2 Capability `Merchandising`.
- **Frontend Owner-Cockpit & Responsibilities Tab:**
  - `ComponentDetailView.vue`: New **Responsibilities / Verantwortlichkeiten** tab to view, assign, and remove owners on any Fact Sheet.
  - `CapabilityMapView.vue`: **"My Capabilities" / "Meine Capabilities"** toggle, Owner tags directly on Capability boxes, and one-click **Quick Question Presets** (*Cloud vs. OnPrem*, *Lifecycle / EoL Risk*, *Make / Buy / Use*, *Business Criticality*).

## [0.4.0] - 2026-12-16

### Added
- **Specifications:** `spec/0002-hierarchical-capability-maps.md`, `spec/0003-custom-attributes.md`, and `spec/0004-element-types-and-attribute-sets.md` linked in `ARCHITECTURE.MD`, `PLAN.MD`, and tracked in TaskMage (`TASKS.md`).
- **Migration `0002` — Configurable Capability Levels, Extended Chain & Custom Attributes:**
  - `capability_levels` (global `Level 1..X`, strict `N-1` hierarchy invariant), `Product` & `SoftwareComponent` meta-types (`Capability -> Product -> Application -> SoftwareComponent -> MicroComponent`), `attribute_definitions`, and `attribute_assignments` (with per-element `is_required`).
  - Dynamic Capability Analytics & Heatmap Rollup Engine (`GET /api/v1/capabilities/analytics`) with `hosting_model` resolution (`Application` attribute + `RUNS_ON` platform fallback) and support for any heatmap-eligible custom attribute.
  - 4-view `CapabilityMapView.vue`: **Nested Box Map**, **Treemap Heatmap**, **Hierarchical List**, and **Vue Flow Hierarchy Graph** with shared Breadcrumb Drilldown.
- **Migration `0003` — Mandatory Element Types & Reusable Attribute Sets:**
  - `element_types` (per `meta_type` and optional `capability_level_number`, enforced as mandatory `element_type_id` on typed levels), `attribute_sets`, `attribute_set_items`, and `element_type_attribute_sets` (seeded with `Application -> Platform` + required `Platform Governance -> Tenant Model`).
  - Full 4-tab Admin Console (`/admin` in `AdminView.vue`): **Capability Levels**, **Custom Attributes**, **Element Types**, and **Attribute Sets**.
  - Live `<DynamicAttributesForm>` embedded in `InventoryView.vue` & `ComponentDetailView.vue` that dynamically switches sections & required markers when changing the Element Type.

## [0.3.0] - 2026-12-16

### Added
- **Branding & UX Preferences:**
  - Custom PanoptiCore SVG logo & favicon (`frontend/public/favicon.svg`), wired into `index.html` and `OnyxNavBar` (`logo-url`).
  - User profile menu (`OnyxUserMenu`) with native Onyx `OnyxColorSchemeMenuItem` (**Light / Dark / Auto** with `prefers-color-scheme` sync) and `OnyxLanguageMenuItem` (**Deutsch / English**, auto-detected from browser preferences with `en-US` fallback).
  - Full `de-DE` and `en-US` translations across all views and Onyx components.
- **Relations UX:**
  - Enriched `GET /api/v1/components/{id}` relations with `source_name`, `source_type`, `target_name`, `target_type` and rendered clickable `<OnyxLink>` Fact Sheet links with type badges in `ComponentDetailView.vue`.
- **Phase 3 — Automatic ARM Diagrams, Capability Map & Impact Analysis:**
  - Backend ARM engine (`backend/internal/arm/generator.go`): `GET /api/v1/arm/diagrams/generate` (`scope=product|domain`, enforcing Schwarz ARM Platform rule), pinned diagram persistence (`/api/v1/arm/diagrams`), N-hop impact analysis (`/api/v1/arm/impact/{id}`), and hierarchical Capability Map (`/api/v1/capabilities/map`).
  - Enriched ARM seed landscape (`Merchandising` & `E-Commerce` domains, `Shopping Basket` upstream consumer, `STACKIT Cloud Foundry` platform with internal `SIAM` dependency).
  - Frontend **Vue Flow + `elkjs`** deterministic auto-layout (`src/arm/layout.ts`), live vs. pinned coordinate merging with new-entity notice, SVG export with deep-link stamp (`ArmDiagramView.vue`), `CapabilityMapView.vue`, and N-hop **Impact Analysis** tab in `ComponentDetailView.vue`.

## [0.2.0] - 2026-12-16

### Added
- **Versioned Database Schema (`backend/migrations/0001_init.up.sql` & `.down.sql`):**
  - `users`, `meta_types`, `meta_relation_types`, `components` (with `tsvector` GIN search index), `relations`, append-only `component_versions` & `relation_versions`, and `diagrams`.
  - Seeded Schwarz ARM + EAM meta-model (10 node types, 11 relation types) and initial ARM sample landscape (`Merchandising` -> `Core Catalog` -> `Article Service`).
- **Storage Layer (`backend/internal/store/`):**
  - `PostgresStore` (`pgxpool` + embedded auto-migrations) and `MemoryStore` (for zero-config local dev & unit tests) implementing transactional optimistic locking and immutable version snapshots.
- **Swappable Auth & RBAC (`backend/internal/auth/`):**
  - `Authenticator` interface + `LocalAuthenticator` (bcrypt + HS256 JWT access/refresh tokens) + `RequireAuth` & `RequireRole` (`Viewer`, `Contributor`, `Architect`, `Admin`).
- **Core REST API (`/api/v1`):**
  - `/api/v1/auth/login`, `/api/v1/auth/refresh`, `/api/v1/auth/me`, `/api/v1/metamodel`, `/api/v1/components` (CRUD + `If-Match` optimistic locking + `/versions`), and `/api/v1/relations`.
- **Frontend Onyx UI (`frontend/`):**
  - Typed REST client (`src/api/client.ts`), persistent `useAuthStore` (`local` / `oidc`), router auth guard, `LoginView.vue`, searchable/filterable `InventoryView.vue` (`OnyxTable` + inline create), and `ComponentDetailView.vue` (`OnyxTabs`: *Overview*, *Relations*, *Version History*).

## [0.1.0] - 2026-12-16

### Added
- Project governance & documentation: `PLAN.MD`, `ARCHITECTURE.MD`, `CHANGELOG.MD`, `AGENTS.md`.
- Architecture Decision Records (`adr/0001` through `adr/0005`).
- Functional specification for automatic ARM diagram generation (`spec/0001-arm-diagram-auto-generation.md`).
- `backend/`: Go service scaffolded from `github.com/SchwarzIT/go-template` with dedicated `http.ServeMux`, explicit timeouts, graceful shutdown, `GET /api/v1/health`, `GET /ready`, and table-driven tests (`internal/server`).
- `frontend/`: Vue 3 + TypeScript (`strict: true`) + Vite + Pinia + Vue Router + `vue-i18n` + Onyx (`sit-onyx@1.23.1`) + Vue Flow (`@vue-flow/core`) + `elkjs`, swappable auth store (`local` / `oidc`), Onyx app shell, and Vitest unit tests.
- `deploy/docker-compose.yml`: Local PostgreSQL 16, backend, and frontend container stack.
