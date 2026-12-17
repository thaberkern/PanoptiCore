# SPEC-0009: Generic Public REST API Standard (`v1`)

- **Status:** Proposed
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0003](../adr/0003-auth-abstraction-local-to-idp.md), [ADR-0004](../adr/0004-native-mcp-server.md)
- **Related Specs:** [Advanced Inventory Filters](./0007-advanced-inventory-filters.md), [Custom Attributes](./0003-custom-attributes.md), [Element Types & Attribute Sets](./0004-element-types-and-attribute-sets.md)

---

## 1. Purpose & Core Principles

PanoptiCore exposes a **generic, resource-oriented REST API (`/api/v1`)** designed as a first-class integration surface for external third-party systems (CI/CD pipelines, CMDB/inventory syncs, internal developer portals such as Backstage, BI/reporting exports, and AI agents).

The PanoptiCore Vue frontend is treated as **one API consumer among many** and must not dictate BFF-only response shapes on core domain resources.

### Mandatory Design Rules for All Future API Changes

1. **Contract-First (`openapi.v1.yml`):** Every new route, query parameter, request body, response schema, or error code must be specified in `backend/api/openapi.v1.yml` (OpenAPI 3.1) as part of the change.
2. **Canonical Resources over UI Bundles:** Core endpoints return canonical domain entities. View-specific enrichments (e.g. resolving relation names) are strictly **opt-in** via query parameters (e.g. `?include=relations`), never forced wrapper objects.
3. **Strict Backward Compatibility within `v1`:** No breaking changes to existing `/api/v1` contracts (no removing/renaming fields, no tightening optional fields to required without defaults). Breaking changes require a new major path (`/api/v2`).
4. **Domain Parity with `/mcp`:** Core read/query/write capabilities exposed over REST should remain semantically aligned with the native MCP server (`backend/internal/mcp/server.go`).

---

## 2. Authentication & Machine-to-Machine (M2M) Access

All M2M and interactive authentication flows are abstracted behind `backend/internal/auth` (`auth.Authenticator`) and map to the same normalized `auth.Principal` and RBAC roles (`Viewer`, `Contributor`, `Architect`, `Admin`).

### 2.1 Personal Access Tokens (PAT) / Service Tokens

- **Token Format:** Prefixed opaque bearer token `Authorization: Bearer pc_pat_<random>` (minimum 32 bytes entropy).
- **Storage:** Only the SHA-256 hash (`token_hash`) is persisted in PostgreSQL (`api_tokens` table) and `MemoryStore`; the plaintext token is returned **once** upon creation.
- **Token Metadata:**
  - `id` (UUID), `name` (label), `prefix` (e.g. `pc_pat_8f3a...` for display)
  - `owner_user_id` (UUID), `roles` (`[]domain.Role`, subset of owner's roles or service roles)
  - `expires_at` (`TIMESTAMPTZ`, nullable for non-expiring service tokens if permitted by policy)
  - `last_used_at` (`TIMESTAMPTZ`), `revoked_at` (`TIMESTAMPTZ`, nullable)
- **Management Endpoints:**
  - `GET /api/v1/auth/tokens` — List caller's own tokens (or all tokens for `Admin`).
  - `POST /api/v1/auth/tokens` — Create a new PAT (returns plaintext token once).
  - `DELETE /api/v1/auth/tokens/{id}` — Revoke a token immediately.

### 2.2 OIDC Client Credentials (Phase 2 IdP Integration)

- When `AUTH_PROVIDER=oidc`, `Authenticator.AuthenticateToken` validates IdP-issued M2M JWTs (via JWKS) and maps IdP client claims/groups to `Principal.Roles` without changing domain handlers.

---

## 3. Resource, Pagination & Mutation Patterns

### 3.1 Uniform Collection Pagination & Sorting

All collection endpoints (`GET /components`, `GET /relations`, `GET /users`, `GET /subscriptions`, `GET /arm/diagrams`, `GET /admin/*`, `GET /auth/tokens`) **must** return the standardized envelope:

```json
{
  "items": [],
  "total": 142,
  "limit": 50,
  "offset": 0
}
```

- **Query Parameters:**
  - `limit`: integer, default `50`, maximum `200`.
  - `offset`: integer, default `0`.
  - `sort`: optional comma-separated field/direction pairs, e.g. `?sort=name:asc` or `?sort=updated_at:desc` (validated against an explicit allowlist per resource).

### 3.2 Canonical Single-Resource Responses & Opt-In Expansion

- **Canonical Resource:** `GET /api/v1/components/{id}` returns the `Component` object directly at the root of the JSON payload.
- **Opt-In Expansion:** Clients needing related entities in one round-trip pass `?include=relations` (or comma-separated expansions), which attaches an optional `relations` (or `_embedded`) field.
- **Migration Note:** Existing BFF-style wrapper responses (e.g. `{ "component": ..., "relations": ... }`) are deprecated for new integrations and will be transitioned via `?include=relations` or `/api/v1` compatibility negotiation without breaking existing frontend calls prematurely.

### 3.3 Partial Updates (`PATCH`) & Optimistic Concurrency

- **JSON Merge Patch (`PATCH`, RFC 7396):**
  - Mutable resources (starting with `PATCH /api/v1/components/{id}`) support `PATCH` with `Content-Type: application/merge-patch+json` or `application/json`.
  - Only provided fields are modified.
  - For `attributes` (`map[string]any`), `PATCH` merges at the key level: provided keys are updated/inserted, keys set to `null` are removed, and omitted keys remain untouched.
  - `PUT` continues to perform full-resource replacement.
- **Optimistic Locking (`ETag` / `If-Match`):**
  - `GET`, `POST`, `PUT`, and `PATCH` responses on versioned resources include `ETag: "<version>"`.
  - `PUT`, `PATCH`, and `DELETE` accept `If-Match: "<version>"`.
  - Version mismatch returns `409 Conflict` (or `412 Precondition Failed` when `If-Match` header fails precondition).

### 3.4 Idempotency & Bulk Operations

- **Idempotency Keys:** `POST` creation/action endpoints accept an optional `Idempotency-Key: <uuid>` header so external clients can safely retry failed network requests without creating duplicates.
- **Bulk Upsert Endpoint:** `POST /api/v1/components/bulk`
  - Accepts up to `100` items per request.
  - Supports `mode`: `"atomic"` (all-or-nothing transaction) or `"partial"` (per-item success/error report).
  - Returns `200 OK` / `207 Multi-Status` with per-item status (`created`, `updated`, `error`).

---

## 4. Standardized Error Format (RFC 9457 Problem Details)

All `4xx` and `5xx` API responses return `Content-Type: application/problem+json` following RFC 9457:

```json
{
  "type": "https://panopticore.io/problems/validation-failed",
  "title": "Validation Failed",
  "status": 400,
  "detail": "Field 'lifecycle_phase' must be one of Plan, PhaseIn, Active, PhaseOut, EndOfLife.",
  "code": "VALIDATION_ERROR",
  "request_id": "req_01JXYZ...",
  "errors": [
    {
      "field": "lifecycle_phase",
      "message": "invalid enum value"
    }
  ]
}
```

### Standard Error Codes

| HTTP Status | `code` | Trigger |
| :--- | :--- | :--- |
| `400` | `VALIDATION_ERROR` / `INVALID_PAYLOAD` | Malformed JSON, missing required field, meta-model/attribute validation failure |
| `401` | `UNAUTHORIZED` | Missing, expired, or invalid bearer token / PAT |
| `403` | `FORBIDDEN` | Valid principal lacking required RBAC role or token scope |
| `404` | `NOT_FOUND` | Resource ID does not exist (or soft-deleted) |
| `409` | `VERSION_CONFLICT` / `DUPLICATE_RESOURCE` | `ETag`/`If-Match` mismatch or duplicate relation/key |
| `429` | `RATE_LIMIT_EXCEEDED` | Token/IP rate limit exceeded (includes `Retry-After` header) |
| `500` | `INTERNAL_ERROR` | Unhandled server error (details logged with `request_id`, never leaked) |

---

## 5. Edge, Security & Discoverability Standards

- **Request Tracing (`X-Request-Id`):** Every response includes `X-Request-Id` (propagated from incoming request header if valid, otherwise generated) and is attached to all `slog` entries via `internal/log`.
- **Configurable CORS Middleware:** Controlled via `CORS_ALLOWED_ORIGINS` (disabled/strict by default in production; explicitly configurable for external web integrations).
- **Rate Limiting:** Configurable per-token / per-IP token-bucket rate limiter returning `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset`, and `429` with `Retry-After`.
- **OpenAPI Distribution:**
  - `backend/api/openapi.v1.yml` is the single source of truth for `/api/v1`.
  - Served at `GET /api/v1/openapi.yaml` (and optional interactive docs at `GET /api/v1/docs`, toggleable via `ENABLE_API_DOCS=true|false`).

---

## 6. Endpoint Classification (Preventing BFF Drift)

All endpoints under `/api/v1` fall into one of three categories:

1. **Core Domain Resources** (`/components`, `/relations`, `/metamodel`, `/admin/*`, `/auth/tokens`):
   - Strictly generic, canonical schemas, full CRUD + `PATCH` + `/query` + `/bulk`, RFC 9457 errors, uniform pagination.
2. **Stateless Domain Computations** (`/arm/diagrams/generate`, `/arm/impact/{id}`, `/capabilities/analytics`):
   - Graph/analytics computations exposed as generic domain services. Must return semantic domain structures without UI-framework-specific presentation properties (no CSS classes, pixel offsets, or Onyx token names).
3. **Workspace / UI State** (`/filters`, `/arm/diagrams` pinned layouts):
   - User/team convenience state. Core third-party integrations must never depend on these endpoints.

---

## 7. Governance Checklist for Future Changes

Every PR introducing or modifying `/api/v1` endpoints must verify:

- [ ] `backend/api/openapi.v1.yml` updated and validated.
- [ ] Core resource payloads contain no UI-only fields (use `?include=...` if expansion is needed).
- [ ] Collection endpoints return `{ items, total, limit, offset }`.
- [ ] Mutations support `ETag` / `If-Match` (where versioned) and `PATCH` for partial updates.
- [ ] Errors return RFC 9457 `application/problem+json` with stable `code` and `request_id`.
- [ ] RBAC roles and PAT scopes enforced and tested in both `MemoryStore` and `PostgresStore` (`server_test.go`).
