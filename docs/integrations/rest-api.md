# Public REST API (OpenAPI 3.1)

PanoptiCore exposes a contract-first **OpenAPI 3.1** REST API under `/api/v1` (`SPEC-0009`).

## OpenAPI Specification

- **YAML Contract:** `GET /api/v1/openapi.yaml` (served directly from `backend/api/openapi.v1.yml`)
- **Interactive Docs:** `GET /api/v1/docs` (when enabled)

## Authentication: JWT & Personal Access Tokens (PATs)

### Interactive / Session JWT
Obtain a short-lived Bearer token via `POST /api/v1/auth/login` (Local) or pass your Company IdP OIDC token (`AUTH_PROVIDER=oidc`).

### Machine-to-Machine Personal Access Tokens (`pc_pat_...`)
For CI/CD pipelines, SBOM uploads, and external integrations:
1. Create a token via `POST /api/v1/auth/tokens` with explicit role/scope and optional `expires_at`.
2. Store the returned `pc_pat_...` secret securely (only the SHA-256 hash is stored in `api_tokens`).
3. Pass it in requests:
   ```bash
   curl -H "Authorization: Bearer pc_pat_..." https://panopticore.example.com/api/v1/components
   ```
4. Revoke tokens anytime via `DELETE /api/v1/auth/tokens/{id}`.

A token never has more rights than its owner: if the owner's role is lowered, the token follows at once, and deactivating the owner blocks it.

### Managing Users
Admins manage local users through `/api/v1/admin/users`. Creating, resetting or reactivating a user returns a `one_time_password` once. Until the user has set an own password via `PUT /api/v1/auth/password`, all other calls return `403` with the code `PASSWORD_CHANGE_REQUIRED`.

### Synchronizing Employees
`POST /api/v1/employees/bulk` creates and updates up to 5,000 employees, for example from an HR system. It needs a token of a Contributor, and of an Architect for `remove_missing`.

```json
{
  "dry_run": true,
  "remove_missing": false,
  "employees": [
    {
      "external_id": "4711",
      "email": "kim.example@example.org",
      "name": "Kim Example",
      "location": "Berlin",
      "role": "Team Lead",
      "tags": ["SoftwareEngineer"],
      "home_team": "Core Catalog",
      "manager": "robin.example@example.org"
    }
  ]
}
```

- Entries are matched by `external_id` first, then by `email`.
- A missing field stays unchanged, `null` clears it.
- All entries are saved or none. `dry_run` returns the planned changes and errors without saving.
- `remove_missing` deletes employees whose `external_id` is not in the request. Employees without `external_id` are never deleted.
- `manager` is an email address or external ID, teams are given by name or ID.

## Key API Patterns

| Pattern | Endpoint / Header | Description |
| :--- | :--- | :--- |
| **Canonical Resource Expansion** | `GET /api/v1/components/{id}?include=relations` | Returns Fact Sheet with embedded relations in a single round-trip. |
| **Partial Updates (RFC 7396)** | `PATCH /api/v1/components/{id}` | JSON Merge Patch with key-level merging on `attributes` and `If-Match` optimistic locking. |
| **Bulk Upsert** | `POST /api/v1/components/bulk` | Atomic or partial batch upserts with `Idempotency-Key` support. |
| **Pagination & Sorting** | `?limit=50&offset=0&sort=-updated_at` or `?cursor=...` | Unified `{ items, total, limit, offset }` or cursor-based infinite scroll. |
| **RFC 9457 Problem Details** | `Content-Type: application/problem+json` | Structured errors with `type`, `title`, `status`, `detail`, `code`, `request_id`, and `errors[]`. |

## Rate Limiting & CORS

- Global rate limits return `X-RateLimit-Limit`, `X-RateLimit-Remaining`, and `429 Too Many Requests` with `Retry-After`.
- Configure `CORS_ALLOWED_ORIGINS` for browser-based external clients.
