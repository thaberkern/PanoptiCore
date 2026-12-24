# SPEC-0018: Quality Seal & Asset Ownership

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0004](../adr/0004-native-mcp-server.md)
- **Related Specs:** [SPEC-0007](./0007-advanced-inventory-filters.md), [SPEC-0009](./0009-generic-public-rest-api.md), [SPEC-0010](./0010-data-driven-eam-kpis.md), [SPEC-0011](./0011-inventory-list-tree-and-columns.md), [SPEC-0016](./0016-admin-ui-ergonomics-and-level-reordering.md)

---

## 1. Purpose & Scope

Ensure continuous data accuracy and accountability for architecture assets by introducing:
1. A mandatory/first-class **Asset Owner (`owner_user_id`)** field on Fact Sheets, searchable from PanoptiCore user records.
2. A **Quality Seal (`quality_seal`)** mechanism on all Fact Sheets **from `Application` upwards** in the EAM/ARM hierarchy (`Application`, `Product`, `Capability`, `Domain`).

The Quality Seal represents a periodic confirmation by the assigned Asset Owner that all Fact Sheet data is accurate and up to date. Confirmation intervals are configurable individually per asset in the Admin area (falling back to a global default interval). If the owner does not confirm within the configured interval, the seal **breaks** (`broken`). PanoptiCore automatically notifies owners via email **14 days (2 weeks) prior to seal expiration** and prompts them to review and confirm their asset data.

### 1.1 Eligible Asset Types (Scope)
- **In Scope (Quality Seal & Owner):** `Capability` (Level 1–x), `Product`, `Application`, `SoftwareComponent` (*Component*), `MicroComponent` (*Micro Component*), `Domain`, `Team`, `DataObject`, `Service`, and `BusinessFunction`.
- **Out of Scope for Quality Seal:** `Diagram` (visual layout entities).

---

## 2. Functional Requirements

### 2.1 Asset Owner (`owner_user_id`)
- Every `Component` Fact Sheet from `Application` upwards exposes a dedicated `owner_user_id` field referencing a PanoptiCore user (`users.id`).
- Users can be searched and selected via a type-ahead / searchable user picker backed by PanoptiCore user records (`display_name`, `email`).
- `owner_user_id` complements the existing `owner_team_id` (`Team` Fact Sheet reference) and `Subscriptions` (`Responsible`/`Accountable`).
- Existing KPI predicate `meta:has_owner` (`SPEC-0010`) evaluates `owner_user_id != nil` in addition to `owner_team_id != nil` and `Owner` subscriptions.

### 2.2 Quality Seal Lifecycle & States
Each eligible asset (`Application`, `Product`, `Capability`, `Domain`) has a Quality Seal state machine:

| Status | Meaning | Transition Triggers |
| :--- | :--- | :--- |
| `unverified` | Initial state for newly created assets or assets without an owner / prior confirmation. | Default on creation; or when `owner_user_id` is cleared (`NULL`). |
| `valid` | Confirmed by the assigned Owner (or Admin override) and within the configured interval (`now() < quality_seal_expires_at`). | `POST /api/v1/components/{id}/quality-seal/confirm` sets `confirmed_at = now()`, `expires_at = now() + effective_interval_days`, `reminder_sent_at = NULL`. |
| `broken` | The confirmation interval elapsed without a renewal (`now() >= quality_seal_expires_at`). | Automatically transitioned by the background Quality Seal scheduler (and guarded on read/filter evaluation). |

- **Expiring Soon Indicator (Derived):** When `quality_seal_status == 'valid'` and `quality_seal_expires_at <= now() + reminder_lead_days` (default `14` days), the UI and API expose a derived flag `quality_seal_expiring_soon: true` to highlight upcoming renewals before the seal breaks.
- **Authorization for Confirmation:**
  - Only the currently assigned `owner_user_id` (or an `Admin` user as an auditable override) may confirm the Quality Seal.
  - Confirmation requires `owner_user_id` to be set on the asset (`422 Unprocessable Entity` / `ErrValidation` if no owner is assigned).
- **Owner Change Behavior:**
  - If `owner_user_id` is changed to another user while `valid`, the seal remains `valid` until `quality_seal_expires_at`, and upcoming reminder emails are addressed to the new owner.
  - If `owner_user_id` is removed (`NULL`), `quality_seal_status` resets to `unverified` and `quality_seal_expires_at` is cleared.
- **Versioning & Audit Trail:**
  - Every Quality Seal confirmation, expiration (`broken`), or Admin interval change records an immutable snapshot in `component_versions` with a descriptive `change_reason`.

### 2.3 Individual & Global Interval Configuration (Admin)
- **Three-Tier Interval Resolution:**
  1. **Per-Asset Instance Override (`quality_seal_interval_days` on `components`):** Individual interval for a specific Fact Sheet (`NULL` = inherit).
  2. **Per-Asset-Type / Capability-Level Interval (`quality_seal_type_intervals`):** Individual interval configured in `/admin` for `Capability` (per Level `1..x`), `Product`, `Application`, `SoftwareComponent`, and `MicroComponent`.
  3. **Global Default (`quality_seal_settings.default_interval_days`):** Fallback default (default: `180` days) and `reminder_lead_days` (default: `14` days).
- Changing an asset's interval immediately recalculates `quality_seal_expires_at` based on `quality_seal_confirmed_at` (if previously confirmed):
  - If the new `expires_at` is in the past and the seal was `valid`, the seal transitions to `broken`.
  - If the new `expires_at` is in the future and the seal was `broken` (because the interval was extended), it may transition back to `valid` (or remain `broken` until confirmed — default: recalculate `expires_at` and transition to `broken` if `expires_at <= now()`).

### 2.4 Email Notification (2 Weeks Before Expiration)
- **Lead Time:** PanoptiCore notifies the assigned Owner **14 days (`reminder_lead_days`)** before `quality_seal_expires_at`.
- **Idempotency:** `quality_seal_reminder_sent_at` ensures that at most one reminder email is sent per confirmation cycle. Confirming the seal resets `quality_seal_reminder_sent_at = NULL`.
- **Mail Content:**
  - Recipient: `owner.email`
  - Subject: `[PanoptiCore] Quality Seal expiring soon: <Asset Name> (<Type>)`
  - Body: Asset name, meta-type, expiration date, and a direct link to the Fact Sheet (`<APP_BASE_URL>/components/<id>?action=confirm-seal`) instructing the owner to review and confirm the data.
- **Mailer Abstraction (`backend/internal/mail`):**
  - `Mailer` interface (`Send(ctx, Message) error`).
  - `SMTPMailer` configured via `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM`, `SMTP_TLS`, `APP_BASE_URL`.
  - Without `SMTP_HOST`, no emails are created. Since v0.21.0, reminders are tasks and part of the daily summary (SPEC-0027).

---

## 3. Data Model (Migration `0013_quality_seal_and_owner`)

### 3.1 `components` Table Extensions
- `owner_user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL`
- `quality_seal_status TEXT NOT NULL DEFAULT 'unverified'` (`CHECK (quality_seal_status IN ('unverified', 'valid', 'broken'))`)
- `quality_seal_interval_days INTEGER NULL` (`CHECK (quality_seal_interval_days IS NULL OR quality_seal_interval_days > 0)`)
- `quality_seal_confirmed_at TIMESTAMPTZ NULL`
- `quality_seal_confirmed_by UUID NULL REFERENCES users(id) ON DELETE SET NULL`
- `quality_seal_expires_at TIMESTAMPTZ NULL`
- `quality_seal_reminder_sent_at TIMESTAMPTZ NULL`
- Indexes:
  - `idx_components_owner_user_id ON components(owner_user_id) WHERE deleted_at IS NULL`
  - `idx_components_quality_seal_status ON components(quality_seal_status, quality_seal_expires_at) WHERE deleted_at IS NULL`

### 3.2 `quality_seal_settings` Table
- `id INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1)` (singleton row)
- `default_interval_days INTEGER NOT NULL DEFAULT 180 CHECK (default_interval_days > 0)`
- `reminder_lead_days INTEGER NOT NULL DEFAULT 14 CHECK (reminder_lead_days >= 0)`
- `updated_by TEXT NOT NULL DEFAULT ''`
- `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`

---

## 4. REST API (`/api/v1`), Filtering & MCP (`/mcp`)

All endpoints conform to [`SPEC-0009`](./0009-generic-public-rest-api.md) (RFC 9457 Problem Details, `ETag`/`If-Match`, pagination).

### 4.1 User Search
- `GET /api/v1/users?q=<query>&limit=<n>&offset=<m>` (`Viewer+`)
  - Filters users case-insensitively by `display_name` or `email` when `q` is provided.

### 4.2 Component / Quality Seal Endpoints
- `Component` DTO additions:
  - `owner_user_id` (`*UserID`, writable on `POST`/`PUT`/`PATCH`)
  - `owner_user` (`*UserSummary`, read-only resolved summary `{ id, display_name, email }`)
  - `quality_seal_status` (`unverified | valid | broken`, read-only via normal CRUD; managed by seal workflow)
  - `quality_seal_interval_days` (`*int`, read-only via normal CRUD; managed via Admin endpoint)
  - `quality_seal_effective_interval_days` (`int`, resolved from asset override or global default)
  - `quality_seal_confirmed_at` (`*time.Time`)
  - `quality_seal_confirmed_by` (`*UserID`)
  - `quality_seal_confirmed_by_user` (`*UserSummary`, read-only)
  - `quality_seal_expires_at` (`*time.Time`)
  - `quality_seal_expiring_soon` (`bool`, derived)
- `POST /api/v1/components/{id}/quality-seal/confirm` (`Contributor+`)
  - Validates asset type is in `Application | Product | Capability | Domain`, has `owner_user_id`, and caller is `owner_user_id` or `Admin`.
  - Returns updated `Component` with `ETag`.

### 4.3 Admin Quality Seal Endpoints
- `GET /api/v1/admin/quality-seal/settings` (`Viewer+` / `Admin`)
- `PUT /api/v1/admin/quality-seal/settings` (`Admin`) — updates `default_interval_days` and `reminder_lead_days`.
- `GET /api/v1/admin/quality-seal/assets` (`Admin`, paginated) — supports `?q=`, `?type=`, `?status=` (`unverified|valid|broken|expiring_soon`), `?limit=`, `?offset=`.
- `PUT /api/v1/admin/quality-seal/assets/{id}` (`Admin`) — payload `{ "interval_days": 90 | null }` to set or clear per-asset interval.

### 4.4 Advanced Filtering & Sorting (`SPEC-0007`, `SPEC-0011`, `SPEC-0013`)
- Both in-memory `MatchesFilter` (`filter_eval.go`) and PostgreSQL SQL pushdown (`postgres.go`) support:
  - `quality_seal_status`: `eq`, `neq`, `in`, `not_in`, `is_empty`, `is_not_empty`
  - `quality_seal_expires_at`: `gt`, `gte`, `lt`, `lte`, `is_empty`, `is_not_empty`
  - `owner_user_id`: `eq`, `neq`, `in`, `not_in`, `is_empty`, `is_not_empty`
- Inventory column configuration (`SPEC-0011`) adds `owner` and `quality_seal` columns (sortable and toggleable).
- KPI evaluator (`SPEC-0010`) supports `meta:quality_seal_valid` (`true | false`) in addition to updated `meta:has_owner`.

### 4.5 Native MCP Tools (`SPEC-0004` ADR / `internal/mcp`)
- `confirm_quality_seal(component_id)` — confirms the Quality Seal for an eligible asset on behalf of the authenticated principal.
- `search_components` / `get_component` — include `owner_user_id` and `quality_seal_*` fields and support filtering by `quality_seal_status` and `owner_user_id`.

---

## 5. Background Worker (`StartQualitySealScheduler`)

- Started in `backend/cmd/panopticore-api/main.go` with configurable interval (`QUALITY_SEAL_CHECK_INTERVAL`, default `1h`; `0` disables).
- On each tick:
  1. **Expire overdue seals:** Transition all non-deleted eligible assets where `quality_seal_status = 'valid'` and `quality_seal_expires_at <= now()` to `broken`, appending a `component_versions` audit entry.
  2. **Send 14-day reminders:** Query all non-deleted eligible assets where `quality_seal_status = 'valid'`, `owner_user_id IS NOT NULL`, `quality_seal_expires_at > now()`, `quality_seal_expires_at <= now() + reminder_lead_days`, and `quality_seal_reminder_sent_at IS NULL`. Send email via `Mailer` and record `quality_seal_reminder_sent_at = now()`.

---

## 6. Frontend UI (`sit-onyx`, Vue 3 + TypeScript)

1. **Fact Sheet Detail (`ComponentDetailView.vue`):**
   - **Owner Field:** Searchable user selector (`GET /api/v1/users?q=...`) displaying the assigned owner's name and email, editable in the Fact Sheet overview for `Application`, `Product`, `Capability`, `Domain` (and optionally other types).
   - **Quality Seal Panel / Badge:** Shown for `Application`, `Product`, `Capability`, `Domain`. Displays status `OnyxTag` (`Valid`, `Expiring Soon`, `Broken`, `Unverified`), confirmation timestamp & confirmer, expiration date, effective interval, and a **Confirm Quality Seal** action button (enabled when an owner is assigned and the current user is the owner or an Admin).
2. **Inventory & Filter Bar (`InventoryView.vue`, `AdvancedFilterBar.vue`):**
   - Filter builder supports `Quality Seal Status` (`valid`, `broken`, `unverified`), `Quality Seal Expires At`, and `Owner` (searchable user dropdown).
   - Inventory table & tree view support `Owner` and `Quality Seal` columns with status badges.
3. **Admin View (`AdminView.vue`):**
   - New **Quality Seal** tab (`AdminQualitySealManager.vue`) following `SPEC-0016` ergonomics:
     - Form to configure global `default_interval_days` and `reminder_lead_days`.
     - Searchable/paginated table of assets (`Application` and above) allowing admins to set or clear individual `quality_seal_interval_days` per asset.
4. **i18n (`frontend/src/i18n/index.ts`):**
   - Full English (`en`) and German (`de`) translations for all Quality Seal and Owner UI labels, statuses, and admin controls.

---

## 7. Acceptance Criteria

1. Fact Sheets of type `Application`, `Product`, `Capability`, and `Domain` support assigning an `owner_user_id` searched from PanoptiCore users.
2. Eligible Fact Sheets display a Quality Seal status (`unverified`, `valid`, `broken`) and allow the assigned Owner (or Admin) to confirm data accuracy.
3. Inventory Advanced Filters and API queries can filter and sort by `quality_seal_status` and `owner_user_id`.
4. Administrators can configure both the global default interval and per-asset confirmation intervals in `/admin`.
5. Expired seals automatically transition to `broken`.
6. Owners receive an email notification 14 days prior to seal expiration (at most once per cycle), verified by unit tests using a mock `Mailer`.
