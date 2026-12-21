# ADR-0003: Swappable Auth Abstraction (Lean Local JWT to Company IdP OIDC/SIAM)

- **Status:** Accepted
- **Date:** 2026-12-16

## Context

PanoptiCore targets 10,000 users and will integrate with the Company Identity Provider (OIDC / SIAM) for Single Sign-On (SSO) later. For initial development and early adoption, we need a lean, self-contained authentication mechanism without coupling business logic or frontend views to a specific IdP.

## Decision

1. **Backend (`internal/auth`):**
   - Define an `Authenticator` interface returning a normalized `Principal { UserID, Email, DisplayName, Roles[] }`.
   - **Phase 1 (`local`):** Local `users` table (argon2id/bcrypt password hash, role) with `/api/v1/auth/login` and `/api/v1/auth/refresh` issuing signed JWTs, plus a configurable dev-seed admin user.
   - **Phase 2 (`oidc`):** Drop-in `OIDCAuthenticator` validating Company IdP JWTs via cached JWKS and mapping IdP groups to PanoptiCore roles (`Viewer`, `Contributor`, `Architect`, `Admin`).
   - Selected via configuration (`AUTH_PROVIDER=local|oidc`) with zero changes to domain handlers or MCP tools.

2. **Frontend (`frontend/src/stores/auth.ts`):**
   - Wrap authentication behind `useAuthStore` (Pinia) and `VITE_AUTH_PROVIDER=local|oidc`.
   - In `local` mode, render an Onyx login page; in `oidc` mode, redirect to the Company IdP authorization flow.

## Consequences

- Zero rework when migrating to Company IdP / SIAM SSO.
- Consistent RBAC enforcement across both REST (`/api/v1`) and MCP (`/mcp`) endpoints.
