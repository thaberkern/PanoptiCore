# ADR-0004: Native MCP Server Support in the Go Backend

- **Status:** Accepted
- **Date:** 2026-12-16

## Context

External AI agents, developer tools, and enterprise assistants should be able to query, analyze, and (when authorized) update PanotpiCore's Enterprise Architecture data and ARM models directly without scraping or custom glue scripts.

## Decision

Embed a **Model Context Protocol (MCP)** server natively inside the Go backend at `/mcp` (Streamable HTTP / SSE transport):

- **Shared Security:** Reuses the exact same `internal/auth.Authenticator` and RBAC middleware as `/api/v1`.
- **MCP Resources:**
  - `eam://metamodel` — Active node types, relation types, and field schemas.
  - `eam://components/{id}` — Fact Sheet details, current version, and relations.
  - `eam://arm/product/{id}` — Product/Application Macro Architecture context.
  - `eam://arm/domain/{id}` — Domain-level ARM landscape context.
- **MCP Tools:**
  - Read: `search_components`, `get_arm_context`, `generate_arm_diagram`, `get_impact_analysis`, `get_component_history`.
  - Write (RBAC-checked): `upsert_component`, `create_relation`.

## Consequences

- Single binary, single source of truth, and identical RBAC + versioning audit trail whether changes originate from the Vue UI, REST API, or an MCP client.
