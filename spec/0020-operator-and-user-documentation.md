# SPEC-0020: Operator & User Documentation (GitHub Pages / VitePress)

- **Status:** Approved
- **Related ADRs:** [ADR-0001](../adr/0001-monorepo-and-scaffolding.md), [ADR-0003](../adr/0003-auth-abstraction-local-to-idp.md), [ADR-0004](../adr/0004-native-mcp-server.md)
- **Related Specs:** [SPEC-0009](./0009-generic-public-rest-api.md), [SPEC-0013](./0013-high-performance-scaling-architecture.md), [SPEC-0015](./0015-quality-security-and-testing-hardening.md), [SPEC-0017](./0017-architecture-decision-records.md), [SPEC-0018](./0018-quality-seal-and-asset-ownership.md)

---

## 1. Purpose & Scope

PanoptiCore requires a unified, publicly hostable **English documentation portal** targeting **End Users**, **Administrators**, **Operators**, and **API/MCP Integrators**.

The documentation is built as a static site using **VitePress**, styled in the **Harbor Mint** design system (`frontend/src/styles/mokka-theme.css`) for visual parity with the PanoptiCore web application, and hosted via **GitHub Pages** using an automated **GitHub Actions** workflow.

### 1.1 Target Audiences
1. **End Users (Architects, Product Owners, Contributors, Viewers):** Daily workflows across Inventory (List/Tree & Advanced Filters), Capability Maps & Heatmaps, ARM Diagrams & Impact Analysis, Architecture Decision Records (ADRs), Component SBOMs, and Quality Seal / Asset Ownership.
2. **Administrators:** Meta-model configuration (Capability Levels & Reordering, Element Types, Attribute Sets, Custom Attributes), 4-phase CSV Import Wizard, Data-driven EAM KPIs & Targets, ADR Types, and Quality Seal intervals.
3. **Operators (Platform / DevOps / SRE):** Production installation, configuration, scaling, backup/restore, and observability across three supported deployment targets:
   - **Docker Compose** (`deploy/docker-compose.yml` & `deploy/scripts/`)
   - **Kubernetes** (`deploy/k8s/panopticore.yaml` with PgBouncer, Redis, HPA, Ingress)
   - **Cloud Foundry** (`deploy/cf/manifest.yml` with Go + Staticfile buildpacks and service bindings)
4. **Integrators & AI Engineers:** Public REST API (`OpenAPI 3.1`, Personal Access Tokens, `PATCH`, bulk upserts, RFC 9457) and Native MCP Server (`/mcp` resources & tools).

---

## 2. Technology & Visual Design Requirements

### 2.1 Static Site Generator
- **Framework:** **VitePress** (`docs/package.json`), leveraging the repository's existing Node.js / Vite / Vue 3 ecosystem.
- **Language:** English (`lang: 'en-US'`).
- **Search:** Built-in VitePress local full-text search (`provider: 'local'`).
- **Diagrams:** Native **Mermaid** rendering (`vitepress-plugin-mermaid` + `mermaid`) directly in Markdown for architecture diagrams, deployment topologies, and lifecycle state machines.
- **Dead-Link Prevention:** VitePress strict link checking (`ignoreDeadLinks: false`) enforced during CI builds.

### 2.2 Harbor Mint Design System Parity
The VitePress theme (`docs/.vitepress/theme/`) must mirror PanoptiCore's **Harbor Mint** visual identity:
- **Typography:** Self-hosted `Geist` (UI/prose) and `Geist Mono` (code/CLI/tokens) webfonts in `docs/public/fonts/`.
- **Light Mode Tokens:**
  - Background: `#F5F7FA` / Surface: `#FFFFFF` / Surface-2: `#F7F9FB`
  - Foreground: `#0F1B2D` / Muted: `#5F6B7E` / Border: `#E4E8EE`
  - Brand Accent (Mint): `#0A7A58` (text), `#2CCB98` (strong), `#3EE6B0` (accent), `#DDFBF0` (soft)
  - Deep Navy Accent: `#0B2545`
- **Dark Mode Tokens:**
  - Background: `#0A1322` / Surface: `#0F1B2E` / Surface-2: `#13223A`
  - Foreground: `#E7EDF5` / Muted: `#8A9AB2` / Border: `#1C2A40`
  - Brand Accent (Mint): `#3EE6B0` / `#5EF0C2`
- **Branding:** PanoptiCore SVG favicon (`docs/public/favicon.svg`) and custom hero/card styling matching Onyx/Harbor-Mint surfaces.

### 2.3 Screenshots & Media Assets
- UI screenshots are stored under `docs/public/images/` and referenced with clean relative/base-aware Markdown paths.
- A contributor guide (`docs/contributing/screenshots.md`) documents resolution, Harbor-Mint light/dark capture conventions, and naming standards.

---

## 3. Information Architecture (`docs/`)

```text
docs/
├── .vitepress/
│   ├── config.mts                 # Site config, nav, sidebar, search, Mermaid
│   └── theme/
│       ├── index.ts               # Custom theme entry
│       └── harbor-mint.css        # Harbor Mint CSS tokens & overrides
├── public/
│   ├── favicon.svg
│   ├── fonts/                     # Geist & Geist Mono woff2
│   └── images/                    # UI screenshots
├── index.md                       # Landing page (Users, Admins, Operators, Integrators)
├── user-guide/
│   ├── index.md
│   ├── inventory-and-filters.md
│   ├── capability-maps.md
│   ├── arm-diagrams.md
│   ├── adrs-and-sbom.md
│   └── quality-seal-and-ownership.md
├── admin-guide/
│   └── index.md
├── operator-guide/
│   ├── index.md                   # Architecture, Env Vars, Health, Backup/Restore
│   ├── docker-compose.md          # Docker Compose & Linux ops scripts
│   ├── kubernetes.md              # K8s manifests, PgBouncer, Redis, HPA, k6
│   └── cloud-foundry.md           # CF manifest.yml, buildpacks, VCAP_SERVICES, routes
├── integrations/
│   ├── rest-api.md                # OpenAPI 3.1, PATs, Bulk, RFC 9457
│   └── mcp.md                     # Native MCP Server (/mcp)
├── contributing/
│   └── screenshots.md             # UI screenshot guidelines
├── mcp.md                         # Preserved / linked legacy entry if referenced
└── package.json
```

---

## 4. Cloud Foundry Deployment Artifacts (`deploy/cf/`)

To support the Cloud Foundry operator documentation with a concrete, reproducible baseline:
- `deploy/cf/manifest.yml`: Defines two CF applications:
  1. `panopticore-api` (`go_buildpack`, `GOPACKAGENAME: github.com/thaberkern/panopticore/backend/cmd/panopticore-api`, `/api/v1/health` HTTP health check, service bindings for PostgreSQL and optional Redis).
  2. `panopticore-web` (`staticfile_buildpack`, serving `frontend/dist` with SPA `pushstate: enabled`).
- `deploy/cf/Staticfile`: Staticfile buildpack configuration (`root: dist`, `pushstate: enabled`).
- `docs/operator-guide/cloud-foundry.md` documents `cf push`, route mapping (`/api` and `/mcp` routed to `panopticore-api`), `VCAP_SERVICES` / `DATABASE_URL` & `REDIS_URL` wiring, OIDC/local auth secrets via `cf set-env`, and scaling.

---

## 5. GitHub Pages CI/CD (`.github/workflows/docs.yml`)

- **Triggers:** `push` to `main` (paths: `docs/**`, `.github/workflows/docs.yml`) and `workflow_dispatch`.
- **Permissions:** `contents: read`, `pages: write`, `id-token: write`.
- **Jobs:**
  1. `build`: Checks out repo, sets up Node.js 22 with npm cache (`docs/package-lock.json`), runs `npm ci` & `npm run docs:build` in `docs/` (which validates all internal links), and uploads `docs/.vitepress/dist` via `actions/upload-pages-artifact@v3`.
  2. `deploy`: Deploys the artifact to GitHub Pages via `actions/deploy-pages@v4`.

---

## 6. Acceptance Criteria

1. `npm run docs:build` in `docs/` completes with zero errors and zero broken internal links.
2. Rendered site uses Harbor Mint typography (`Geist` / `Geist Mono`) and light/dark color tokens matching `frontend/src/styles/mokka-theme.css`.
3. Operator Guide covers **Docker Compose**, **Kubernetes**, and **Cloud Foundry** (backed by `deploy/cf/manifest.yml` and `deploy/cf/Staticfile`).
4. User Guide, Admin Guide, REST API Guide, and MCP Guide cover all implemented PanoptiCore capabilities (`SPEC-0001` through `SPEC-0018`).
5. `.github/workflows/docs.yml` is valid and configured for GitHub Pages deployment.
