# SPEC-0013: High-Performance Scaling Architecture (>10,000 Users & >30,000 Artifacts)

- **Status:** Approved
- **Related ADRs:** [ADR-0001](../adr/0001-monorepo-and-scaffolding.md), [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md)
- **Related Specs:** [SPEC-0007](./0007-advanced-inventory-filters.md), [SPEC-0010](./0010-data-driven-eam-kpis.md), [SPEC-0011](./0011-inventory-list-tree-and-columns.md), [SPEC-0012](./0012-component-bill-of-materials.md)

---

## 1. Target Workload & Operational Profile

| Dimension | Target |
| :--- | :--- |
| **Registered Users** | `> 10,000` |
| **Peak Concurrency** | Up to `200` parallel active users |
| **Data Volume** | `> 30,000` Fact Sheet artifacts, `> 100,000` relations, `> 150,000` SBOM entries |
| **Read / Write Ratio** | `~90–95%` Reads (Inventory, Tree, Filters, ARM Diagrams, KPIs), `~5–10%` Writes + nightly CI/CD SBOM & bulk imports |
| **Production Runtime** | **Kubernetes** (multi-replica stateless Go API + HPA, **PgBouncer**, **Redis** shared cache) |
| **Local Dev Runtime** | **Docker Compose** (PostgreSQL 16 + in-memory cache fallback) |
| **Inventory Navigation** | **Keyset / Cursor Pagination + Infinite Scroll** (`IntersectionObserver`) |

---

## 2. Performance SLOs

| Endpoint / User Flow | Target p95 | Target p99 |
| :--- | :--- | :--- |
| Inventory query (Cursor/Infinite Scroll, Sort, Advanced & BOM Filters) | `< 150 ms` | `< 350 ms` |
| Hierarchy Tree lazy-expand (1 level) | `< 100 ms` | `< 250 ms` |
| Fact Sheet detail + relations + SBOM | `< 100 ms` | `< 200 ms` |
| Capability Map Analytics / Heatmap & KPI Scorecard | `< 300 ms` | `< 600 ms` |
| Auto ARM Diagram generation (Product / Domain) | `< 250 ms` | `< 500 ms` |

---

## 3. Database & SQL Pushdown (Migration `0010_scaling_closure_and_indexes`)

Eliminate all Go-side full-table scans (`QueryComponents`, `QueryComponentTree`, `GetCapabilityAnalytics`, `loadRolledUpBOMs`):

### 3.1 Full Parameterized SQL Pushdown
- Compile `AdvancedFilter` (`AND` / `OR`) rules directly into parameterized PostgreSQL `WHERE` clauses (`$1..$N`):
  - Fixed fields: indexed columns (`type`, `element_type_id`, `lifecycle_phase`, `tags @> ARRAY[$n]`, `name ILIKE $n`).
  - Custom attributes (`attr:<key>`): validated against `attribute_definitions` and queried via `attributes->>$n` / `attributes @> $n::jsonb`.
  - Correlated BOM rules (`bom:package`): compiled into `EXISTS (SELECT 1 FROM component_bom_entries b JOIN component_hierarchy_closure ch ON ch.descendant_id = b.component_id WHERE ch.ancestor_id = c.id AND ...)` for instant rolled-up SBOM filtering.

### 3.2 Materialized Hierarchy Closure Table (`component_hierarchy_closure`)
- Table `component_hierarchy_closure (ancestor_id UUID, descendant_id UUID, depth INT, PRIMARY KEY (ancestor_id, descendant_id))` including self-rows (`depth = 0`).
- Maintained transactionally on component/relation writes (plus rebuild helper).
- Turns recursive Capability rollups, Tree filter path visibility, KPI scope evaluation, and child-component BOM rollups into single indexed `JOIN`s (`< 20 ms`).

### 3.3 High-Scale Indexes
- `CREATE EXTENSION IF NOT EXISTS pg_trgm;` + `GIN (name gin_trgm_ops)` for fast substring search.
- `GIN (attributes jsonb_path_ops)` for fast JSONB containment queries.
- Composite keyset index `(updated_at DESC, id DESC) WHERE deleted_at IS NULL` and `(LOWER(name) ASC, id ASC) WHERE deleted_at IS NULL`.
- Optional read-replica split via `DATABASE_READ_URL` for heavy analytics/KPI/reporting reads.

---

## 4. Keyset / Cursor Pagination & Infinite Scroll

- Replace `OFFSET`-heavy deep paging with **Keyset / Cursor Pagination** (`O(log N)` even at artifact #30,000+):
  - Request accepts `cursor` (opaque base64url token encoding `(sort_value, id)`) and `limit` (default `50`, max `200`).
  - Response returns `{ items, next_cursor, has_more, total }` (retaining `offset` backwards compatibility for external REST API v1 clients).
- **Frontend (`InventoryView.vue`):**
  - Uses an `IntersectionObserver` sentinel at the bottom of the Flat List and Tree Root list to transparently append the next batch via `next_cursor` while scrolling (showing a subtle loading row and total count).
  - Resets cursor cleanly whenever sort order, search query, or Advanced Filters change.

---

## 5. Multi-Tier Caching, Go Tuning & Async Jobs

### 5.1 Swappable Cache Abstraction (`internal/cache`)
- Interface `Cache` with `Get`, `Set`, `InvalidatePrefix`:
  - **Local / Docker Compose:** `MemoryCache` (bounded LRU with TTL, zero external dependencies).
  - **Production / Kubernetes:** `RedisCache` enabled automatically when `REDIS_URL` is configured.
- **Cached Read Hotspots (90–95% read profile):**
  - `metamodel` (TTL 5 min, invalidated on admin meta-model/attribute/type changes)
  - `capabilities/analytics`, `kpis/evaluate`, and `arm/diagrams` (TTL 60 s, invalidated on component/relation/BOM writes)
- **HTTP Efficiency:** `gzip` response compression middleware + `ETag` / `If-None-Match` (`304 Not Modified`) + per-client token-bucket rate limiting.

### 5.2 Go Runtime, Connection Pooling & Kubernetes (`deploy/k8s/`)
- Set `GOMEMLIMIT` to ~80% of container memory limit alongside `automaxprocs`.
- Tune `pgxpool` (`MaxConns=25`, `MinConns=5`, `MaxConnLifetime=30m`, `MaxConnIdleTime=5m`) per replica; deploy **PgBouncer** (`transaction` pooling mode) in front of PostgreSQL in Kubernetes.
- Provide production-ready Kubernetes manifests under `deploy/k8s/` (stateless API Deployment, HPA scaling on CPU/RPS, Frontend Deployment, PgBouncer, Redis, readiness/liveness probes).

### 5.3 Asynchronous Bulk Import / Export Jobs (`async_jobs`)
- Large CSV/Excel (`.xlsx`) bulk imports/exports and batch SBOM uploads run asynchronously via `POST /api/v1/jobs/import` / `POST /api/v1/jobs/export` with status polling (`GET /api/v1/jobs/{id}`), preventing request timeouts and keeping interactive API workers responsive.

---

## 6. Frontend Performance Optimizations

- **Route-Level Code Splitting (`frontend/src/router/index.ts`):** Lazy-load heavy views (`ArmDiagramView`, `CapabilityMapView`, `AdminView`) via dynamic `() => import(...)` so `elkjs` and `@vue-flow/core` load on demand and the initial app bundle drops from ~2.3 MB to `< 350 KB`.
- **Debounced Search (300 ms) + `AbortController`:** Cancel superseded in-flight inventory/filter requests automatically while typing.

---

## 7. Observability & Load Testing (`deploy/loadtest/`)

- **Prometheus Metrics (`GET /metrics`):** Expose HTTP latency histograms (`p50`/`p95`/`p99` per route), `pgxpool` active/idle connections, cache hit/miss counters, and Go runtime/GC stats.
- **Scale Seed & `k6` Suite (`deploy/loadtest/`):**
  - Seed generator populating **35,000 artifacts**, **100,000 relations**, and **150,000 BOM entries**.
  - `k6` load test simulating **200 concurrent active VUs** (90% reads: Infinite Scroll inventory, Advanced/BOM filters, Tree expand, ARM diagrams, KPIs; 10% writes) asserting all p95/p99 SLOs as automated pass/fail thresholds.
