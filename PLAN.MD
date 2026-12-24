# PanoptiCore — Implementation Plan

**Goal:** Enterprise Architecture Management (EAM) platform (Ardoq / LeanIX style) implementing the **Schwarz Architecture Runtime Model (ARM)**, designed for **10,000 users**, with **built-in versioning**, **lean local auth swappable to Company IdP (OIDC/SIAM)**, and **native MCP server support**.

---

## Documentation & Governance

- [ARCHITECTURE.MD](./ARCHITECTURE.MD) — System architecture overview linking to all ADRs and Specs.
- [CHANGELOG.MD](./CHANGELOG.MD) — Versioned release history (Keep a Changelog + SemVer).
- `/adr/` — Architecture Decision Records (`0001`–`0010`).
- `/spec/` — Numbered functional & technical specifications (`0001`–`0020`, indexed in [ARCHITECTURE.MD](./ARCHITECTURE.MD)).
- `/docs/` — VitePress Operator & User Documentation portal (`SPEC-0020`, Harbor Mint design, GitHub Pages).
- [AGENTS.md](./AGENTS.md) — Exact build, lint, test, and migration commands.

---

## Phase 1 — Foundation, Governance & Scaffolding
- [x] Create `PLAN.MD`, `ARCHITECTURE.MD`, `CHANGELOG.MD`, `/adr/0001..0005`, and `/spec/0001-arm-diagram-auto-generation.md`
- [x] Scaffold `backend/` using `github.com/SchwarzIT/go-template` (`Makefile`, `golangci-lint`, `log/slog`, `automaxprocs`, `distroless` Dockerfile)
- [x] Scaffold `frontend/` aligned with `vue-blueprint.schwarz` (Vue 3 + TypeScript strict + Vite + Pinia + Vue Router + SCSS + `sit-onyx` + `vue-i18n` + `@vue-flow/core`)
- [x] Add `deploy/docker-compose.yml` (PostgreSQL 16 + backend + frontend) and `/api/v1/health` + `/ready` endpoints
- [x] Update `AGENTS.md` with verified commands

---

## Phase 2 — Meta-Model, Versioning Schema & Lean Auth
- [x] Versioned DB migrations (`0001_init`): `meta_types`, `meta_relation_types`, `components`, `relations`, append-only `component_versions` & `relation_versions`, `diagrams`, and `tsvector` GIN full-text search
- [x] Seed Schwarz ARM + EAM canonical meta-model types and relation types
- [x] Auth abstraction (`internal/auth`): `Authenticator` interface, `Principal`, Phase 1 `LocalAuthenticator` (JWT + bcrypt + dev admin seed), and RBAC (`Viewer`, `Contributor`, `Architect`, `Admin`)
- [x] Frontend `useAuthStore` + `AuthProvider` (`local` vs `oidc`) with Onyx login view
- [x] Core REST API (`/api/v1`): CRUD, pagination, filtering, `If-Match` optimistic locking, and version history endpoints
- [x] Core Onyx UI: `OnyxAppLayout`, `OnyxNavBar`, `OnyxTable` inventory with search/filter/create, and `OnyxPageLayout` + `OnyxTabs` Fact Sheet detail & version history view

---

## Phase 3 — Visual ARM Diagrams, Auto-Generation & Capability Maps
- [x] Implement `/spec/0001-arm-diagram-auto-generation.md`:
  - `GET /api/v1/arm/diagrams/generate` (`scope=product|domain`, enforcing ARM Platform rules)
  - Vue Flow + `elkjs` deterministic auto-layout (compound Domain/Team/Platform containers, cross-domain edges)
  - Live vs. Pinned diagram persistence with coordinate merging and diff notices
  - SVG export stamped with timestamp & PanoptiCore deep-link
- [x] Hierarchical Capability Map (`CapabilityMapView.vue` + heatmap overlay + `/api/v1/capabilities/map`)
- [x] N-hop upstream/downstream impact analysis (`/api/v1/arm/impact/{id}` + Impact tab in Fact Sheet detail)

---

## Phase 4 — Native MCP Server, Company IdP & 10k-User Scale
- [x] Native MCP Server (`/mcp`, documented in `docs/mcp.md`) sharing `Authenticator` + RBAC:
  - Resources: `eam://metamodel`, `eam://capabilities/map`, `eam://components/{id}`, `eam://arm/product/{id}`, `eam://arm/domain/{id}`
  - Tools: `search_components`, `get_arm_context`, `generate_arm_diagram`, `query_capability_heatmap`, `get_impact_analysis`, `get_component_history`, `upsert_component`, `create_relation`
- [ ] Company IdP sign-in with OpenID Connect, group-to-role mapping and emergency access (`SPEC-0028`)
- [x] 10,000-user hardening (`SPEC-0013`): Migration `0011` (`pg_trgm`, closure table, keyset indexes, `async_jobs`), Cursor/Infinite Scroll, Redis/Memory cache (`internal/cache`), `gzip` + Prometheus `/metrics`, async export jobs, K8s manifests (`deploy/k8s/panopticore.yaml`), and `k6` load test suite (`deploy/loadtest/k6-10k-users.js`)

---

## Phase 5 — Quality, Security & Test Coverage Hardening (`SPEC-0015`)
- [x] **Security Hardening (`t-qa-01`):** Production secret enforcement (`APP_ENV=production`), `http.MaxBytesReader` (2 MB JSON cap), strict per-IP rate limit on `/api/v1/auth/login` & `/refresh`, CSV formula injection protection (`sanitizeCSVCell`), and HTTP security headers (`X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy`, `Permissions-Policy`).
- [x] **Code Modularization & Bundle Splitting (`t-qa-02`):** Lazy route imports in `router/index.ts` and Vite `manualChunks` (`vendor-elk`, `vendor-vue-flow`, `vendor-onyx`, `vendor-vue`) reducing initial entry bundle from `2,306 KB` to **`57.9 KB`** (`18.0 KB` gzip).
- [x] **Backend Test Coverage & Postgres Integration Suite (`t-qa-03`):** Direct unit tests for `internal/auth` (`81.5%`) and `internal/store` (`64.8%`), expanded `internal/mcp` tests (`50.3%`), and `//go:build integration` test suite (`postgres_integration_test.go`) verified against PostgreSQL 16 (`internal/...` total statement coverage raised from `45.1%` to **`65.2%`**).
- [x] **Frontend Unit Tests (`t-qa-04`):** Vitest suites for `relationLabels.spec.ts`, `csvSanitize.spec.ts`, `auth.spec.ts`, and `preferences.spec.ts` (`11/11` tests across 4 files).

---

## Governance & Data Quality (`SPEC-0018`)
- [x] **Quality Seal & Asset Ownership (`SPEC-0018`):** Migration `0013_quality_seal_and_owner`, first-class `owner_user_id` with user search (`GET /api/v1/users?q=...`), Quality Seal lifecycle (`unverified` / `valid` / `broken`) for `Application` and above, per-asset Admin intervals, inventory filtering & sorting, `internal/mail` + `internal/qualityseal` 14-day email reminder scheduler, MCP `confirm_quality_seal`, and Onyx UI.
- [x] **Linux Server Operations Scripts (`SPEC-0019`):** Production `deploy/docker-compose.yml` & `deploy/.env.example`, `deploy/scripts/{install,update,backup,restore}.sh`, `deploy/scripts/lib/common.sh`, and `deploy/README.md`.

---

## UI Consistency (`SPEC-0021`)
- [x] **Harbor UI Consistency & Usability (`SPEC-0021`, v0.16.0):** Shared `harbor-ui.css` layer with `pc-*` primitives and `PageHeader`, single-row toolbars with live search, dialogs for create/edit, confirmed deletes, Admin settings navigation with deep links, shared ADR form, complete DE/EN i18n and a working `vue-tsc` typecheck.
- [x] **Harbor Vue Component Library & Onyx Removal (`SPEC-0022`, `ADR-0006`, v0.17.0):** Own `H*` components with unit tests, all views migrated, `sit-onyx` and its overrides removed.
- [x] **UI Review Follow-up (`SPEC-0021`, v0.18.0):** Guard for unsaved changes, filters active only on apply, fixed dialog actions, sticky inventory names, shared diagram canvas for the capability graph, translated values, narrow-screen fixes.

---

## User Management (`SPEC-0023`)
- [x] **Local User Management & Roles (`SPEC-0023`, v0.19.0):** Admin section for users, one-time passwords, deactivation with immediate effect on sessions and PATs, role-aware UI.

---

## Organization (`SPEC-0024`)
- [x] **Teams, Employees & Organization Chart (`SPEC-0024`, `ADR-0007`, v0.20.0):** Employees with tags, locations and team membership, reporting line with free role names, responsible team per product, filterable line and product organization charts, CSV import and bulk API.

---

## Transformation, Risk & Collaboration
- [x] **Technology Risk & End of Support (`SPEC-0026`, `ADR-0008`, v0.21.0):** Technology catalog, matching with BOM entries, risk levels in inventory, KPIs and capability map, optional vulnerability data.
- [x] **Surveys & Tasks (`SPEC-0027`, `ADR-0009`, v0.21.0):** Task list per user, surveys for responsible people with transfer to Fact Sheets, daily email summary.
- [x] **Roadmap, Initiatives & Scenarios (`SPEC-0025`, `ADR-0010`, v0.21.0):** Lifecycle dates, initiatives with planned changes, timeline and landscape at a date, then scenarios with comparison and approval.
