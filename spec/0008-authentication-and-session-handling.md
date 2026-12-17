# SPEC-0008: Authentication, Silent Token Refresh & Session-Expiry Redirect

- **Status:** Approved
- **Related ADRs:** [ADR-0003](../adr/0003-auth-abstraction-local-to-idp.md)

---

## 1. Purpose

Eliminate dead-end `401 Unauthorized` error messages on active pages when a user's JWT/session expires. Instead, transparently refresh expired access tokens when a valid refresh token is available, and automatically redirect to `/login` with a clear notice and return URL when the session is definitively expired.

---

## 2. Central 401 Interceptor (`frontend/src/api/client.ts`)

All authenticated API calls pass through `request()`:
1. On HTTP `401 Unauthorized` (excluding `/api/v1/auth/login` and `/api/v1/auth/refresh`):
   - **Single-Flight Silent Refresh:** If a `refresh_token` is present, call `POST /api/v1/auth/refresh` once (concurrent `401` calls await the same in-flight promise) and replay the original request with the refreshed `access_token`.
   - **Automatic Redirect:** If refresh fails or no `refresh_token` exists, invoke `onUnauthorized()`:
     1. Clear Pinia + `localStorage` session (`authStore.clearSession()`).
     2. Navigate to `/login?reason=session_expired&redirect=<currentFullPath>` (skipping if already on `/login`).

---

## 3. Proactive Router Guard & Return-to-Page Login

- **Router Guard (`frontend/src/router/index.ts`):** Checks JWT `exp` claim before entering protected routes; if already expired (and no valid refresh succeeds), clears session and redirects immediately to `/login?reason=session_expired&redirect=<to.fullPath>`.
- **Login Page (`frontend/src/views/LoginView.vue`):**
  - Displays a bilingual (`de-DE` / `en-US`) session-expired notice when `query.reason === "session_expired"`.
  - After successful login, redirects back to `query.redirect` (validated as a safe internal path starting with `/` and not `//`, fallback `/inventory`), preserving active filter URLs (`?filter=...`).
