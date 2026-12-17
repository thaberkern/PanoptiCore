# SPEC-0016: Admin UI Ergonomics — Reorderable Capability Levels & Icon Action Buttons

- **Status:** Approved
- **Related ADRs:** [ADR-0001](../adr/0001-monorepo-and-scaffolding.md)
- **Related Specs:** [SPEC-0002](./0002-hierarchical-capability-maps.md), [SPEC-0003](./0003-custom-attributes.md), [SPEC-0004](./0004-element-types-and-attribute-sets.md), [SPEC-0010](./0010-data-driven-eam-kpis.md), [SPEC-0011](./0011-inventory-list-tree-and-columns.md)

---

## 1. Purpose

Improve usability and visual density across all `/admin` management screens by:
1. Allowing Administrators to **reorder Capability Levels** effortlessly via Up/Down icon buttons and drag-and-drop.
2. Replacing text-based row action buttons (*Edit*, *Delete*, *↑*, *↓*) across all Admin tables with native **`OnyxIconButton`** controls using `@sit-onyx/icons` and accessible tooltips.

---

## 2. Reorderable Capability Levels

### 2.1 Backend API (`PUT /api/v1/admin/capability-levels/reorder`, `RoleAdmin`)
- **Request Body:** `{ "order": [1, 3, 2] }` — array of existing `level_number` values in their desired new sequence (`1..N`).
- **Atomic Execution (`MemoryStore` & `PostgresStore`):**
  - Validates that `order` is a permutation of the currently configured `level_number`s.
  - Updates `capability_levels` (`name`, `description`, `color_token`) transactionally onto positions `1..N`.
  - Remaps `attributes.level_number` on existing `Capability` components consistently so no assigned Capabilities lose their level mapping or violate foreign keys.
  - Invalidates the `metamodel` cache automatically.
- **Response:** Updated ordered list `{ "items": [CapabilityLevel, ...] }`.

### 2.2 Frontend UX (`AdminView.vue` → *Capability Levels*)
- Each row supports:
  - **Drag-and-drop** (`draggable="true"`, drop target highlight) to move a level directly to a new position.
  - **Move Up / Move Down** `OnyxIconButton` controls (`iconArrowSmallUp` / `iconArrowSmallDown`, disabled on first/last row respectively).

---

## 3. Consistent `OnyxIconButton` Row Actions Across All Admin Masks

| Action | Component & Icon (`@sit-onyx/icons`) | Color |
| :--- | :--- | :--- |
| **Edit / Bearbeiten** | `<OnyxIconButton :icon="iconEdit" :label="t('admin.edit')" />` | `neutral` |
| **Delete / Löschen** | `<OnyxIconButton :icon="iconTrash" :label="t('admin.delete')" color="danger" />` | `danger` |
| **Move Up / Nach oben** | `<OnyxIconButton :icon="iconArrowSmallUp" :label="t('admin.moveUp')" />` | `neutral` |
| **Move Down / Nach unten** | `<OnyxIconButton :icon="iconArrowSmallDown" :label="t('admin.moveDown')" />` | `neutral` |

### Covered Admin Views
- `frontend/src/views/AdminView.vue` (*Capability Levels*, *Custom Attributes*, *Element Types*, *Attribute Sets*)
- `frontend/src/components/InventoryColumnsEditor.vue` (*Inventory Columns* up/down reordering)
- `frontend/src/components/AdminKpisManager.vue` (*KPIs & Targets* edit/delete actions)
