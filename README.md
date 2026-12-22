# PanoptiCore

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](./LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](./backend)
[![Vue 3](https://img.shields.io/badge/Vue-3%20%2B%20TypeScript-4FC08D?logo=vuedotjs&logoColor=white)](./frontend)
[![OpenAPI](https://img.shields.io/badge/OpenAPI-3.1-6BA539?logo=openapiinitiative&logoColor=white)](./backend/api/openapi.v1.yml)
[![MCP](https://img.shields.io/badge/MCP-Native_Server-7C3AED)](./docs/mcp.md)
[![Docs](https://img.shields.io/badge/Docs-GitHub_Pages-3EE8B0)](https://thaberkern.github.io/PanoptiCore/)

**PanoptiCore** is an open-source, data-driven **Enterprise Architecture Management (EAM)** platform inspired by Ardoq and SAP LeanIX. It combines a canonical **EAM + Architecture Runtime Model (ARM)** meta-model, **Capability-Based Planning**, **target-driven Architecture KPIs**, a **contract-first Public REST API (`/api/v1`)**, and a **native Model Context Protocol (MCP) server (`/mcp`)** for AI agents.

📖 **[Read the documentation](https://thaberkern.github.io/PanoptiCore/)** — [User Guide](https://thaberkern.github.io/PanoptiCore/user-guide/) · [Admin Guide](https://thaberkern.github.io/PanoptiCore/admin-guide/) · [Operator Guide](https://thaberkern.github.io/PanoptiCore/operator-guide/) · [REST API](https://thaberkern.github.io/PanoptiCore/integrations/rest-api) · [MCP](https://thaberkern.github.io/PanoptiCore/integrations/mcp)

![PanoptiCore dashboard with the EAM KPI scorecard](./docs/public/images/dashboard-kpi-scorecard.png)

---

## Key Features

- **Canonical EAM & ARM Meta-Model with 3-Layer Versioning:**
  - Typed Fact Sheets (`Capability`, `Product`, `Application`, `SoftwareComponent`, `MicroComponent`, `Service`, `DataObject`, `Domain`, `Team`, `Platform`) with mandatory per-level **Element Types**, reusable **Attribute Sets**, and admin-configurable **Custom Attributes**.
  - Directed, validated relations with duplicate protection, optional validity windows, and append-only version history (`ETag` / `If-Match` optimistic locking).
- **Automatic ARM Diagrams & N-Hop Impact Analysis:**
  - Auto-generated Product & Domain ARM diagrams powered by **Vue Flow** and **`elkjs`** compound layouts, supporting live vs. pinned layouts and SVG export.
  - Depth-bounded upstream/downstream **N-hop Impact Analysis** for change-risk evaluation.
- **Hierarchical Capability Maps & Heatmaps:**
  - Configurable Capability Levels (`L1..Lx`) traversing `Capability → Product → Application → SoftwareComponent → MicroComponent` with Nested Box, Treemap Heatmap, Hierarchical List, and Graph views plus RACI Ownership subscriptions.
- **Data-Driven EAM KPIs & Landscape Heatmap:**
  - Declarative KPI engine (`ratio_pct`, `count`, `number_agg`) reusing the boolean `AND`/`OR` filter engine plus built-in governance predicates (`meta:has_owner`, `meta:attributes_complete`, `meta:has_relation`, `meta:updated_within_days`).
  - Scoped **target values & traffic-light thresholds** (`global`, `domain`, `capability`, `team`), automated trend snapshots, topic-grouped compact scorecard, and interactive **System Landscape KPI Heatmap** with bidirectional drilldown & rollup.
- **Generic Public REST API (`v1`) & Native MCP Server (`/mcp`):**
  - Contract-first **OpenAPI 3.1** (`GET /api/v1/openapi.yaml`), **Personal Access Tokens (`pc_pat_*`)**, `PATCH` (RFC 7396 JSON Merge Patch), `POST /api/v1/components/bulk`, `Idempotency-Key`, **RFC 9457** `application/problem+json` errors, configurable CORS, and token-bucket rate limiting.
  - Native Streamable HTTP JSON-RPC 2.0 **MCP Server** exposing 4 URI resources and **12 tools** (Fact Sheet search/query, ARM diagrams, KPI evaluation & trends, BOM/SBOM search, impact analysis, and mutations) sharing the same RBAC & auth layer.
- **Teams, Employees & Organization Chart:**
  - Employees with tags, locations and team membership, line and product organization charts with filters, CSV import and a bulk API for synchronization.
- **Modern Harbor Mint UI:**
  - Vue 3 + TypeScript (`strict: true`) + Pinia + Harbor Mint theme (`Geist` / `Geist Mono`, light/dark/auto mode, DE & EN i18n), infinite-scroll & tree inventory views, boolean visual rule builder, and Admin CSV Import Wizard.

---

## Screenshots

| Inventory & Filters | Capability Map |
| :---: | :---: |
| ![Inventory with the advanced filter builder](./docs/public/images/inventory-advanced-filters.png) | ![Capability map in box view](./docs/public/images/capability-map-nested.png) |
| **Fact Sheet & Quality Seal** | **ARM Diagram** |
| ![Fact Sheet overview with the Quality Seal panel](./docs/public/images/fact-sheet-overview.png) | ![Domain ARM diagram](./docs/public/images/arm-diagram-domain.png) |

---

## System Architecture

```mermaid
flowchart TB
    subgraph Clients["Clients & Consumers"]
        UI["Web UI (frontend/)<br/>Vue 3 + TypeScript + Pinia<br/>Harbor Mint UI · Vue Flow + elkjs"]
        EXT["Third-Party Integrators<br/>CI/CD · CMDB · Backstage · BI<br/>(Bearer JWT / pc_pat_* M2M Tokens)"]
        AI["AI Agents & IDEs<br/>OpenCode · Claude · Custom Agents<br/>(Streamable HTTP JSON-RPC 2.0)"]
    end

    subgraph Edge["Go Backend Edge Layer (backend/internal/server)"]
        MW["Edge Middleware<br/>X-Request-Id · CORS · Rate Limiter<br/>Idempotency-Key · RFC 9457 Errors"]
        AUTH["Auth & RBAC (internal/auth)<br/>Swappable Authenticator (Local JWT / PAT / OIDC)<br/>Roles: Viewer · Contributor · Architect · Admin"]
    end

    subgraph API["API & Protocol Layer"]
        REST["Generic Public REST API (/api/v1)<br/>88 Routes · ETag/If-Match · PATCH · Bulk<br/>OpenAPI 3.1 (/api/v1/openapi.yaml)"]
        MCP["Native MCP Server (/mcp)<br/>4 URI Resources · 12 EAM/ARM/KPI/BOM Tools"]
    end

    subgraph Domain["Domain Engines (backend/internal/)"]
        META["Meta-Model & Graph Core<br/>Fact Sheets · Element Types · Attribute Sets<br/>3-Layer Versioning · Boolean Filter Engine"]
        ARM["ARM & Capability Engine (internal/arm)<br/>Auto Diagram Extractor · N-Hop Impact<br/>Hierarchical Capability Rollups"]
        KPI["Data-Driven KPI Engine (internal/kpi)<br/>Declarative Rules · Scoped Targets<br/>Landscape Heatmap · Snapshot Scheduler"]
        CSV["CSV Import & BOM Engine<br/>Admin CSV Wizard · CycloneDX / SBOM"]
    end

    subgraph Storage["Persistence Layer (backend/internal/store)"]
        REPO["Repository Interface<br/>PostgresStore (Prod) · MemoryStore (Dev/Tests)"]
        PG[("PostgreSQL 16 (pgxpool)<br/>11 SQL Migrations · JSONB Attributes<br/>tsvector GIN Full-Text Search")]
    end

    UI -->|"HTTPS / JSON (/api/v1)"| MW
    EXT -->|"HTTPS / JSON + PAT"| MW
    AI -->|"Streamable HTTP (/mcp)"| MW

    MW --> AUTH
    AUTH --> REST
    AUTH --> MCP

    REST --> META & ARM & KPI & CSV
    MCP --> META & ARM & KPI

    META & ARM & KPI & CSV --> REPO
    REPO --> PG
```

---

## Quick Start

### Option 1: Docker Compose (Recommended)

Start PostgreSQL 16, the Go API (`:8080`), and the Frontend (`:5173` / `:80`):

```bash
docker compose -f deploy/docker-compose.yml up --build
```

- **Frontend:** `http://localhost:5173` (or configured port in `deploy/docker-compose.yml`)
- **API Health:** `http://localhost:8080/api/v1/health`
- **OpenAPI 3.1 Spec:** `http://localhost:8080/api/v1/openapi.yaml`
- **MCP Endpoint:** `http://localhost:8080/mcp`
- **Default Local Admin:** `admin@panopticore.local` / `admin123` (override via `ADMIN_EMAIL` / `ADMIN_PASSWORD`)

### Option 2: Local Development

**Backend (`backend/`):**

```bash
cd backend
make run        # Starts API on :8080 (uses MemoryStore if DATABASE_URL is unset)
make test       # Runs all Go unit & HTTP handler tests
make lint       # Runs golangci-lint
```

**Frontend (`frontend/`):**

```bash
cd frontend
npm install
npm run dev     # Starts Vite dev server (proxies /api and /mcp to http://localhost:8080)
npm test        # Runs Vitest unit tests
npm run build   # Runs vue-tsc --noEmit + Vite production build
```

---

## API & AI Agent Integration

- **OpenAPI 3.1 Specification:** Embedded in the server binary and served at `GET /api/v1/openapi.yaml` (source: [`backend/api/openapi.v1.yml`](./backend/api/openapi.v1.yml)).
- **Machine-to-Machine Access:** Create scoped Personal Access Tokens (`pc_pat_*`) via `POST /api/v1/auth/tokens` and pass them as `Authorization: Bearer pc_pat_...`.
- **Native MCP Server:** Connect OpenCode, Claude, or custom MCP clients directly to `POST /mcp` using any Bearer JWT or PAT. See [`docs/mcp.md`](./docs/mcp.md) for full resource URIs, tool schemas, and `curl` examples.

---

## Repository Structure

```text
.
├── backend/              # Go API, domain engines (arm, kpi, csvimport, mcp) & SQL migrations
├── frontend/             # Vue 3 + TypeScript + Pinia + Harbor Mint UI + Vue Flow
├── deploy/               # Docker Compose stack (PostgreSQL 16 + backend + frontend)
├── adr/                  # Architecture Decision Records (ADR-0001..0007)
├── spec/                 # Numbered Functional & Technical Specs (SPEC-0001..0022)
├── docs/                 # VitePress documentation site (user, admin, operator & integration guides)
├── ARCHITECTURE.MD       # Architecture overview linking all ADRs & Specs
├── CHANGELOG.MD          # Semantic Versioning changelog
└── PLAN.MD               # Phased roadmap
```

---

## Documentation

The full documentation is published at **[thaberkern.github.io/PanoptiCore](https://thaberkern.github.io/PanoptiCore/)**:

| Guide | Contents |
| :--- | :--- |
| [User Guide](https://thaberkern.github.io/PanoptiCore/user-guide/) | [Inventory & filters](https://thaberkern.github.io/PanoptiCore/user-guide/inventory-and-filters), [capability maps](https://thaberkern.github.io/PanoptiCore/user-guide/capability-maps), [ARM diagrams & impact analysis](https://thaberkern.github.io/PanoptiCore/user-guide/arm-diagrams), [ADRs & SBOM](https://thaberkern.github.io/PanoptiCore/user-guide/adrs-and-sbom), [Quality Seal & ownership](https://thaberkern.github.io/PanoptiCore/user-guide/quality-seal-and-ownership), [teams & organization chart](https://thaberkern.github.io/PanoptiCore/user-guide/organization) |
| [Admin Guide](https://thaberkern.github.io/PanoptiCore/admin-guide/) | Capability levels, element types, attributes, KPIs & targets, ADR types, Quality Seal, CSV import |
| [Operator Guide](https://thaberkern.github.io/PanoptiCore/operator-guide/) | Configuration and deployment with [Docker Compose](https://thaberkern.github.io/PanoptiCore/operator-guide/docker-compose), [Kubernetes](https://thaberkern.github.io/PanoptiCore/operator-guide/kubernetes) or [Cloud Foundry](https://thaberkern.github.io/PanoptiCore/operator-guide/cloud-foundry) |
| [Integrations](https://thaberkern.github.io/PanoptiCore/integrations/rest-api) | [Public REST API](https://thaberkern.github.io/PanoptiCore/integrations/rest-api), [native MCP server](https://thaberkern.github.io/PanoptiCore/integrations/mcp) |

The sources live in [`docs/`](./docs) and are deployed to GitHub Pages on every push to `master` that changes them. To preview them locally:

```bash
cd docs
npm install
npm run docs:dev
```

**Project & design documents:**

- [Architecture Overview](./ARCHITECTURE.MD)
- [Native MCP Server Guide](./docs/mcp.md)
- [Generic Public REST API Standard (`SPEC-0009`)](./spec/0009-generic-public-rest-api.md)
- [Data-Driven EAM KPIs & Targets (`SPEC-0010`)](./spec/0010-data-driven-eam-kpis.md)
- [Changelog](./CHANGELOG.MD)

---

## License

PanoptiCore is licensed under the **Apache License 2.0** — see the [`LICENSE`](./LICENSE) file for details.
