# SPEC-0011: Inventory List/Tree Views, Server-Side Sorting, Large-Dataset Paging & Configurable Columns

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md)
- **Related Specs:** [SPEC-0002](./0002-hierarchical-capability-maps.md), [SPEC-0003](./0003-custom-attributes.md), [SPEC-0007](./0007-advanced-inventory-filters.md)

---

## 1. Purpose

Scale PanoptiCore's Inventory view to **> 30,000 artifacts** while giving architects both a classic **flat list** and an expandable **hierarchical tree list** (toggleable via top-right icon buttons), **server-side sorting across all columns**, **paginated / lazy-loaded fetching**, and **two-tier configurable table columns** (global Admin default + per-user individual override).

---

## 2. View Modes & Top-Right Icon Toggle

Directly above the Inventory table on the top right, two compact icon toggle buttons switch between:
1. **Flat List (`view=list`, default):** Paginated Fact Sheet table (`25` / `50` / `100` items per page) with total count and page navigation (`OnyxPagination` / Prev-Next).
2. **Hierarchy Tree List (`view=tree`):** Expandable tree table (`▸` / `▾`) following the canonical PanoptiCore hierarchy:
   `Capability (L1 -> L2 -> LX)` → `Product` (`SUPPORTS_CAPABILITY`) → `Application` (`CONTAINS_APPLICATION` / `REALIZES_FUNCTION`) → `SoftwareComponent` (`CONTAINS_COMPONENT`) → `MicroComponent` (`CONTAINS_MICROCOMPONENT`).
   - Top-level roots are paginated (`limit=50, offset=0`).
   - Each row exposes `has_children` and `child_count`; expanding a row lazy-loads its direct children via `POST /api/v1/components/tree` (`parent_id`), with a **"Load more..."** button if a parent has more children than the page limit.

---

## 3. Server-Side Sorting Across All Columns

- Every visible column is sortable (`ASC` / `DESC`) by clicking the column header (`▲` / `▼`):
  - **Fixed fields:** `name`, `type`, `element_type`, `lifecycle_phase`, `version`, `description`, `updated_at`, `created_at`.
  - **Custom attributes (`attr:<key>`):** Sorted server-side on `attributes->>'<key>'` across the entire matching dataset (not just the current page).
- `GET /api/v1/components`, `POST /api/v1/components/query`, and `POST /api/v1/components/tree` accept `sort_by` and `sort_dir` (`asc` | `desc`).

---

## 4. Two-Tier Configurable Columns (Migration `0008_inventory_columns`)

Table `inventory_column_configs`:
- `id UUID PRIMARY KEY`
- `user_id UUID NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE` (`NULL` = global Admin default)
- `columns JSONB NOT NULL` — ordered array `[{ "key": "name", "visible": true }, ...]`
- `default_sort_by TEXT NOT NULL DEFAULT 'updated_at'`
- `default_sort_dir TEXT NOT NULL DEFAULT 'desc'`
- `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`

### API Endpoints
- `GET /api/v1/inventory/columns` — Effective config for the authenticated user (user override if saved, else global Admin default; includes `is_custom: boolean`).
- `PUT /api/v1/inventory/columns` — Save personal column selection, ordering, and default sort for the authenticated user.
- `DELETE /api/v1/inventory/columns` — Reset personal override back to the global Admin default.
- `GET /api/v1/admin/inventory-columns` & `PUT /api/v1/admin/inventory-columns` (`RoleAdmin`) — Manage the global default columns for all users.

### UI Entrypoints
- **Admin (`/admin` → *Inventory Columns* tab):** Configure global default columns, visibility, order (`↑` / `↓`), and default sort.
- **Inventory (`InventoryView.vue` → Columns icon/button above table):** Personalize visible columns & order, save individually, or reset to Admin default.
