# SPEC-0015: Quality, Security & Test Coverage Hardening

- **Status:** Approved
- **Related ADRs:** [ADR-0001](../adr/0001-monorepo-and-scaffolding.md), [ADR-0003](../adr/0003-auth-abstraction-local-to-idp.md)
- **Related Specs:** [SPEC-0008](./0008-authentication-and-session-handling.md), [SPEC-0009](./0009-generic-public-rest-api.md), [SPEC-0013](./0013-high-performance-scaling-architecture.md)

---

## 1. Audit Baseline (v0.11.0)

### 1.1 Backend Test Coverage (`go test -coverpkg=./...`)
- **Total cross-package statement coverage:** `45.1%`
  - `internal/arm`: `80.9%`
  - `internal/log`: `78.7%`
  - `internal/csvimport`: `59.7%`
  - `internal/server`: `44.0%`
  - `internal/mcp`: `38.5%`
  - `internal/kpi`: `33.5%`
  - `internal/auth`: `0.0%` direct unit tests (exercised indirectly via `internal/server`)
  - `internal/store`: `0.0%` direct unit tests; `postgres.go` is `0.0%` because `//go:build integration` tests against PostgreSQL are not yet wired.

### 1.2 Frontend Test Coverage & Dependencies
- **Vitest unit tests:** 2 files (`auth.spec.ts`, `preferences.spec.ts`, 7 tests total). No unit/component tests yet for `relationLabels.ts`, `layout.ts`, `AdvancedFilterBar.vue`, `DynamicAttributesForm.vue`, `InventoryView.vue`, or `AdminCsvImportWizard.vue`.
- **Dependency audit (`npm audit`):** 0 production vulnerabilities; 6 dev-dependency advisories in `vitest` (`tinypool`, `@vitest/mocker`) and `vue-tsc` (`minimatch`).

---

## 2. Security Hardening Measures (`t-qa-01`)

1. **Production Secret Enforcement (`APP_ENV=production`):**
   - Fail fast on startup if `JWT_SECRET` is empty, shorter than 32 bytes, or equals the dev fallback.
   - Disable automatic demo/sample data seeding in production unless `SEED_DEMO_DATA=true` is explicitly set, and require a non-default `ADMIN_PASSWORD`.
2. **Request Body Size Limits (`http.MaxBytesReader`):**
   - Wrap all standard JSON endpoints with a `2 MB` body limit middleware (`http.MaxBytesReader`) to prevent memory-exhaustion DoS attacks (preserving `10 MB` for SBOM imports and `20 MB` for CSV imports).
3. **Dedicated Auth Endpoint Rate Limiting:**
   - Apply a strict per-IP rate limiter (`5 req/min`, burst `10`) on `/api/v1/auth/login` and `/api/v1/auth/refresh` independent of the general API rate limit.
4. **CSV Formula Injection Protection:**
   - Prefix exported CSV cells starting with `=`, `+`, `-`, `@`, `\t`, or `\r` with a single quote `'` so spreadsheet applications never execute injected formulas.
5. **HTTP Security Headers & Non-Root Frontend Container:**
   - Set `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: strict-origin-when-cross-origin`, and `Permissions-Policy` in both Go middleware and `frontend/nginx.conf`.
   - Upgrade dev dependencies (`vitest`, `vue-tsc`) to clear `npm audit` findings.

---

## 3. Code Quality & Modularization (`t-qa-02`)

1. **Backend File Decomposition:**
   - Split `backend/internal/server/server.go` (~980 LOC) and `backend/internal/store/postgres.go` (~2,150 LOC) / `memory.go` (~1,150 LOC) into domain-scoped files (`components`, `relations`, `admin`, `kpi`, `bom`, `csvimport`).
2. **Frontend Bundle Splitting (`vite.config.ts` & `router/index.ts`):**
   - Convert route imports to lazy dynamic imports (`() => import(...)`) and configure `manualChunks` for `sit-onyx`, `@vue-flow`, and `elkjs` to reduce initial bundle size from ~2.3 MB to `< 350 KB`.

---

## 4. Test Coverage Expansion (`t-qa-03` & `t-qa-04`)

1. **Backend Unit & Integration Tests (Target: `>= 75%` statement coverage):**
   - Dedicated unit test suites in `internal/auth/auth_test.go` (JWT expiry, refresh, PAT hashing/revocation, RBAC) and `internal/store/store_test.go` (SemVer comparison, CycloneDX/SPDX edge cases, filter operators, sorting).
   - Expand `internal/kpi` and `internal/mcp` tests to cover all tools, resources, and error branches.
   - Add `//go:build integration` test suite (`internal/store/postgres_integration_test.go`) running the full repository contract against PostgreSQL 16 (Schwarz Go Principle 523).
2. **Frontend Unit, Component & E2E Tests:**
   - Add Vitest unit/component tests for `relationLabels.ts`, `AdvancedFilterBar.vue`, `DynamicAttributesForm.vue`, `InventoryColumnsEditor.vue`, and `AdminCsvImportWizard.vue`.
   - Add Playwright E2E smoke suite covering Login → Inventory (List/Tree/Filter) → Fact Sheet Detail (Relations/SBOM) → ARM Diagram → Capability Map → Admin CSV Import.
