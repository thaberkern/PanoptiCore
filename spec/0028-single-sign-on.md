# SPEC-0028: Single Sign-On with OpenID Connect

- **Status:** Approved
- **Related ADRs:** [ADR-0003](../adr/0003-auth-abstraction-local-to-idp.md), [ADR-0004](../adr/0004-native-mcp-server.md), [ADR-0007](../adr/0007-employees-outside-the-fact-sheet-model.md)
- **Related Specs:** [SPEC-0008](./0008-authentication-and-session-handling.md), [SPEC-0009](./0009-generic-public-rest-api.md), [SPEC-0015](./0015-quality-security-and-testing-hardening.md), [SPEC-0023](./0023-local-user-management.md), [SPEC-0024](./0024-teams-employees-and-org-chart.md), [SPEC-0027](./0027-surveys-and-tasks.md)

---

## 1. Purpose & Scope

People sign in to PanoptiCore with their company account. Accounts are created at the first sign-in, and roles come from groups of the company identity provider (IdP). Local user management remains for installations without an IdP.

| Stage | Content |
| :--- | :--- |
| **1 – Sign-in for people** | OpenID Connect, accounts, roles from groups, sign-out, emergency access |
| **2 – Tokens of the IdP** | Access tokens of the IdP for machines and MCP clients |

**Out of scope:** SAML and LDAP, several IdPs at the same time, SCIM, import of teams or employees from the IdP, two-factor login in PanoptiCore (task of the IdP), permissions per Fact Sheet, mapping configuration in the UI.

### 1.1 Decisions

| Topic | Decision | Reason |
| :--- | :--- | :--- |
| Standard | OpenID Connect, Authorization Code Flow with PKCE | Supported by all common IdPs, not tied to one product |
| Session | The backend checks the IdP sign-in and then issues its own PanoptiCore session | IdP tokens never reach the browser. Blocking, roles and PATs work as today |
| Identity | Issuer and subject (`iss`, `sub`), not the email | Emails change and can be reassigned |
| Roles | The IdP is the only source, read at every sign-in | One place for permissions, no manual maintenance for 10,000 users |
| No matching group | No access. A default role can be configured | Access is granted deliberately |
| Emergency access | The account from `ADMIN_EMAIL` can still use its password | A faulty mapping or an IdP outage must not lock out everybody |

### 1.2 Current State

1. `Authenticator` abstracts the sign-in, but `main.go` always creates the `LocalAuthenticator`. `AUTH_PROVIDER` is documented and set in the deployment files, but **has no effect**.
2. The frontend decides with `VITE_AUTH_PROVIDER` when it is built. The finished container image cannot be switched. In `oidc` mode, the sign-in button does nothing.
3. `docs/mcp.md` and `docs/integrations/rest-api.md` state that IdP tokens are accepted. They are not.
4. `users.email` is unique and `password_hash` is mandatory. There is no field for an external identity.
5. Each refresh issues a new token for 24 hours, so an active session never ends. Leaving the company would go unnoticed.
6. Signing out only removes the session in the browser. The refresh token stays valid until it expires.

### 1.3 Deviation from ADR-0003

ADR-0003 plans to send IdP tokens with every request and to check them with JWKS. This spec does so only in stage 2 for machines and MCP. For the browser, the backend exchanges the sign-in for its own session. A new ADR records the change and amends ADR-0003 before the implementation starts.

---

## 2. Sign-in

### 2.1 Flow

1. The sign-in page loads `GET /api/v1/auth/config` and shows *Continue with company sign-in*.
2. `GET /api/v1/auth/oidc/start?redirect=…` creates `state`, `nonce` and PKCE verifier, stores them in an encrypted cookie for ten minutes and redirects to the IdP.
3. The IdP returns to the frontend page `/login/callback` with `code` and `state`.
4. The page removes both values from the address bar and sends them to `POST /api/v1/auth/oidc/callback`.
5. The backend compares `state` with the cookie, exchanges the code with the IdP, checks the ID token, updates the user and returns the same token pair as the local sign-in.
6. The page opens the original address.

- The cookie is `HttpOnly`, `SameSite=Lax` and `Secure`, except on localhost. It is deleted after the first attempt. No shared storage is necessary, any instance can answer the callback.
- Frontend and API must be reachable under the same host. This is already the case in the supplied deployments.
- Parallel sign-ins in several tabs work, because the cookie name contains a part of the `state`.
- With an expired session, the user is sent to the IdP again and usually returns without entering anything. If this fails, the sign-in page appears instead of a loop.

### 2.2 Checks

- Signature with keys from the IdP (JWKS). Allowed are `RS256`, `PS256` and `ES256`. `none` and symmetric methods are always rejected.
- `iss`, `aud`, `azp` if present, `exp`, `iat` and `nonce`, with a tolerance of 60 seconds.
- Keys are cached. An unknown key ID triggers a reload, at most once per minute.
- The return address must be a path within PanoptiCore, as in SPEC-0008. The redirect URI is derived from `APP_BASE_URL`, never from the request.
- Issuer and endpoints require HTTPS, except for localhost.
- Codes, tokens and the client secret never appear in logs or error messages.
- An established library for OpenID Connect is used, no own implementation of the protocol. The ADR names it.

### 2.3 Errors

| Situation | Behavior |
| :--- | :--- |
| No matching group | Page *No access* with the signed-in account and a configurable contact |
| Account blocked in PanoptiCore | Same page, with a note that an admin can unblock it |
| Email missing or already used | Sign-in is rejected, the page shows a reference number, the log contains the reason |
| IdP not reachable | Message with *Try again*. Running sessions continue |
| Cancelled at the IdP | Back to the sign-in page |

The backend starts even if the IdP is not reachable. A wrong or incomplete configuration, however, stops the start with a clear message.

---

## 3. Accounts

### 3.1 First and Further Sign-ins

- An unknown identity with a permitted role gets an account with name, email and role.
- Name, email and role are updated at every sign-in. If the new email belongs to another account, the old one stays and a warning is logged.
- History entries keep the email that was valid at that time.
- An account does not need to be linked to an employee from SPEC-0024. The connection by email works as before.

### 3.2 Existing Local Accounts

If an existing account has the same email, the first SSO sign-in takes it over. Ownership, subscriptions, saved filters and PATs remain. Conditions:

- the IdP confirms the email with `email_verified`, or the operator has set `OIDC_TRUST_EMAIL=true`, because the IdP assigns all emails itself
- the account is not yet linked to another identity
- the account is not the emergency account

After that, the password is removed and all previous sessions end. Without these conditions, the sign-in is rejected. A second account with the same email is never created.

### 3.3 Roles

- `OIDC_ROLE_CLAIM` names the claim with groups or roles, by default `groups`. Nested claims are separated by a dot, for example `realm_access.roles`.
- One variable per role lists the permitted values. The highest matching role applies.
- If the claim is missing or the IdP only refers to a further query because of too many groups, the sign-in is rejected and the log explains it. The operator guide recommends application roles or a filter to groups of this application.
- A changed role takes effect at the next sign-in, after 12 hours at the latest. An admin can block an account immediately.

### 3.4 Blocking and Leaving

- People removed from the IdP can no longer sign in. Their session ends after 12 hours at the latest.
- An admin can block an account in PanoptiCore. A later SSO sign-in does not unblock it.
- **PATs** of SSO accounts are paused if the owner has not signed in for 90 days. They work again after the next sign-in. The token list shows the date. This prevents tokens of former employees from working forever.
- The email summary from SPEC-0027 is also paused for such accounts.

### 3.5 Emergency Account

- Only the account from `ADMIN_EMAIL` can use a password in `oidc` mode. The form is reached through a small link on the sign-in page.
- The account must not use the email of a person. The operator guide recommends a shared mailbox and a password in a safe.
- Every sign-in with it creates a log entry with level `WARN`.
- `OIDC_EMERGENCY_LOGIN=false` switches it off. `panopticore-api -reset-admin` continues to work for this account.

---

## 4. Sessions and Sign-out

- Sessions end 12 hours after sign-in, regardless of refreshes. The start time is part of both tokens. This applies to `oidc` only, local sessions keep their behavior.
- *Sign out* calls the backend, which ends all sessions of this user through `session_version`. This applies to both modes and closes gap 6. The menu item is therefore named *Sign out everywhere*.
- After signing out, a page with *Sign in again* appears. PanoptiCore does not redirect to the IdP automatically, otherwise the user would be signed in again at once.
- With `OIDC_LOGOUT=idp`, the user also signs out at the IdP. The default is `local`, because this would otherwise end the sign-in for all company applications.

---

## 5. Configuration

| Variable | Default | Meaning |
| :--- | :--- | :--- |
| `AUTH_PROVIDER` | `local` | `local` or `oidc`, other values stop the start |
| `OIDC_ISSUER_URL` | – | Address of the IdP, endpoints are read from its discovery document |
| `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` | – | Registration of PanoptiCore as confidential client |
| `OIDC_SCOPES` | `openid profile email` | Some IdPs need a further scope for groups |
| `OIDC_ROLE_CLAIM` | `groups` | Claim with groups or roles |
| `OIDC_ROLE_ADMIN`, `_ARCHITECT`, `_CONTRIBUTOR`, `_VIEWER` | – | Permitted values, separated by commas. At least one for `Admin` is mandatory if emergency access is off |
| `OIDC_DEFAULT_ROLE` | – | Role without a matching group, only `Viewer` is allowed |
| `OIDC_TRUST_EMAIL` | `false` | Take over local accounts without `email_verified` |
| `OIDC_EMERGENCY_LOGIN` | `true` | Emergency account |
| `OIDC_LOGOUT` | `local` | `local` or `idp` |
| `OIDC_SESSION_MAX_HOURS` | `12` | 1 to 24 |
| `OIDC_PAT_MAX_IDLE_DAYS` | `90` | `0` switches the check off |
| `OIDC_SUPPORT_CONTACT` | – | Text on the page *No access* |

- `VITE_AUTH_PROVIDER` is removed. The frontend asks the backend, so one image works for both modes.
- `HTTPS_PROXY` and additional certificate authorities of the system are supported for the connection to the IdP.
- Values with commas in group names, such as LDAP paths, are given as a JSON list.
- **Warning for updates:** Installations that already contain `AUTH_PROVIDER=oidc` have used local sign-in so far. After the update they need the complete configuration. The changelog and `update.sh` point this out.

---

## 6. Data Model

Next free migration, idempotent:

```sql
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS auth_source TEXT NOT NULL DEFAULT 'local',
    ADD COLUMN IF NOT EXISTS oidc_issuer TEXT NULL,
    ADD COLUMN IF NOT EXISTS oidc_subject TEXT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_oidc_identity
    ON users (oidc_issuer, oidc_subject) WHERE oidc_subject IS NOT NULL;
```

- SSO accounts have an empty `password_hash`. Local sign-in rejects accounts with an empty hash or `auth_source = 'oidc'`.
- `last_login_at` is used for the PAT check and set at every SSO sign-in.
- Creating, taking over and updating an account is one store method in one transaction, so two parallel first sign-ins create one account. `PostgresStore` and `MemoryStore` get the same method.
- When changing from `oidc` back to `local`, an admin issues one-time passwords. This sets `auth_source` to `local` and removes the identity.

---

## 7. API

| Endpoint | Access | Purpose |
| :--- | :--- | :--- |
| `GET /api/v1/auth/config` | public | `provider`, `emergency_login`, `support_contact`, no further details |
| `GET /api/v1/auth/oidc/start?redirect=` | public | Redirect to the IdP |
| `POST /api/v1/auth/oidc/callback` | public | `code`, `state`; returns the token pair |
| `POST /api/v1/auth/logout` | signed in | Ends all sessions; returns `idp_logout_url` if configured |
| `POST /api/v1/auth/login` | public | In `oidc` mode only for the emergency account |
| `GET /api/v1/admin/users` | Admin | Now also in `oidc` mode, with `auth_source` |
| `POST /api/v1/admin/users/{id}/deactivate`, `…/reactivate` | Admin | Now also in `oidc` mode, without one-time password for SSO accounts |

- Creating users, changing name or role and resetting passwords remain unavailable in `oidc` mode (`404`).
- Problem codes: `NO_ROLE_ASSIGNED` (403), `ACCOUNT_DISABLED` (403), `ACCOUNT_CONFLICT` (409), `LOGIN_STATE_INVALID` (400), `IDP_UNAVAILABLE` (503).
- `start` and `callback` have their own rate limit. The strict limit of the password sign-in would block many people behind one company proxy in the morning.
- `withIdempotency` does not store responses of the callback, because they contain tokens.
- The last-admin rule of SPEC-0023 does not count SSO accounts, because their role can change at the IdP at any time. The emergency account cannot be blocked while emergency access is on.

---

## 8. Stage 2: Tokens of the IdP

- **Machines:** The API accepts access tokens of the IdP from the client credentials flow, as planned in SPEC-0009. Signature, issuer and an own audience (`OIDC_API_AUDIENCE`) are checked. ID tokens are never accepted as access tokens.
- Machine identities appear in the history with client name. They get at most the role `Architect`.
- **MCP:** `/mcp` publishes metadata for protected resources, so that MCP clients can start the company sign-in themselves. The required version of the MCP specification and support by the IdP are clarified first.
- Until then, PATs are the way for CI/CD and MCP. The two incorrect statements in the documentation are corrected in stage 1.

---

## 9. UI

- **Sign-in page:** one button for the company sign-in, below it the link to the emergency access. The technical name of the provider is no longer shown.
- **Pages:** callback with progress, *No access*, *Signed out*. All usable with keyboard and screen reader.
- **Admin → Users** in `oidc` mode: list with source and last sign-in, actions *Block* and *Unblock*, note that roles come from the IdP. *Create* and *Reset password* are hidden.
- **Account menu:** *Change password* only for accounts with a password.
- All texts in DE and EN.

---

## 10. Input from the IdP Team

These points are needed before the first test with the company IdP. The implementation can start without them.

1. Issuer address and registration of a confidential client per environment
2. Permitted redirect URI `<APP_BASE_URL>/login/callback`, and the address after sign-out if `OIDC_LOGOUT=idp`
3. Name and format of the claim with groups or roles, limit for the number of groups
4. Groups for the four roles and their owners
5. Whether `sub` stays the same for a person in all cases, and whether `email_verified` is supplied
6. Network access from the backend to the IdP, including proxy and certificates

---

## 11. Implementation Steps

**Stage 1**

1. New ADR as amendment of ADR-0003, including the choice of library.
2. Evaluate `AUTH_PROVIDER`, configuration check, `GET /auth/config`, frontend without `VITE_AUTH_PROVIDER`.
3. Migration, account logic and role mapping in both stores.
4. Start, callback and checks against a simulated IdP in the tests.
5. Session limit, sign-out, PAT check, emergency account.
6. UI and user management in `oidc` mode.
7. Optional Keycloak profile in Docker Compose for development, end-to-end check.
8. OpenAPI, operator and admin guide with an example for Keycloak and Microsoft Entra ID, correction of the token statements, `AGENTS.md`, changelog.
9. Test with the company IdP in a test environment.

**Stage 2**

10. IdP tokens for machines, then MCP.

---

## 12. Acceptance Criteria

- A person with a matching group signs in without a PanoptiCore password and returns to the originally opened address, including filters.
- A person without a matching group gets no account and no session.
- Wrong or repeated `state`, wrong `nonce`, foreign audience, foreign issuer, expired token, unknown key and `alg=none` are rejected. There is a test for each case.
- After taking over a local account, its Fact Sheets, subscriptions and PATs are still assigned, and the old password no longer works.
- An unconfirmed email never leads to a takeover of an account.
- Two parallel first sign-ins of one person create one account.
- A role removed at the IdP has no effect after 12 hours at the latest. A blocked account is rejected with the next request.
- With the IdP switched off, running sessions, PATs and the emergency account work, and the backend can be restarted.
- Sign-in works with two backend instances without shared storage.
- After signing out, neither access nor refresh token works.
- The same container image runs in both modes. With `AUTH_PROVIDER=local`, everything except signing out behaves as before.
- No log contains a code, token or client secret.
- Unit, integration and frontend checks pass.
