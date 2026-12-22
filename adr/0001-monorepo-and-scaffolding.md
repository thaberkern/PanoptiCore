# ADR-0001: Monorepo Layout & Template Scaffolding

- **Status:** Accepted
- **Date:** 2026-12-16
- **Amended by:** [ADR-0006](./0006-harbor-vue-components-replace-onyx.md) (own Harbor Vue components replace `sit-onyx`)

## Context

PanoptiCore consists of a Go backend (REST API + native MCP server), a Vue 3 frontend using the Onyx design system, shared deployment definitions, and architecture/specification docs. Schwarz Engineering Principles recommend product-level monorepos and standardized project templates (`SchwarzIT/go-template` and `vue-blueprint.schwarz`).

## Decision

1. **Product-Level Monorepo:**
   - `backend/` — Go application scaffolded with `github.com/SchwarzIT/go-template` (`gt`), using a single `go.mod`, `Makefile`, `golangci-lint`, `log/slog`, `go.uber.org/automaxprocs`, and `distroless` container image.
   - `frontend/` — Vue 3 + TypeScript (`strict: true`) + Vite + Pinia + Vue Router + SCSS + `vue-i18n`, aligned with `vue-blueprint.schwarz` and integrating `sit-onyx` (Onyx Design System) and `@fontsource-variable/source-sans-3` / `source-code-pro`.
   - `deploy/` — Local `docker-compose.yml` (PostgreSQL 16 + backend + frontend).
   - `adr/` & `spec/` — Architecture Decision Records and feature specifications.

2. **Note on `vue-blueprint.schwarz`:**
   - Because `https://vue-blueprint.schwarz/` is behind internal Schwarz SSO, initial scaffolding follows the documented Schwarz Web Frontend Principles and Onyx MCP setup (`sit-onyx@1.23.1`), while keeping ESLint/Prettier config structured so internal `@sit/eslint-config-vue` and `@sit/prettier-config-vue` packages can be enabled when connected to the internal registry.

## Consequences

- Consistent tooling, linting, and container hardening from day one.
- Single repository simplifies cross-cutting API/MCP/UI changes and versioned releases tracked in `CHANGELOG.MD`.
