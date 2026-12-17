# SPEC-0003: Custom Attributes (Frei definierbare Attribute)

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0004](../adr/0004-native-mcp-server.md)
- **Related Specs:** [Hierarchical Capability Maps](./0002-hierarchical-capability-maps.md)

---

## 1. Purpose

Allow administrators to define reusable, typed custom attributes (dropdowns with configurable options, free text, checkboxes, radio buttons, numbers, dates, URLs) and assign them to architecture element types (`Capability`, `Product`, `Application`, `SoftwareComponent`, `MicroComponent`, and any other `meta_type`) with per-element **required (`is_required`)** rules.

---

## 2. Data Model (Migration `0002`)

### 2.1 `attribute_definitions`
| Column | Type | Description |
| :--- | :--- | :--- |
| `id` | `UUID PRIMARY KEY` | Unique definition ID |
| `key` | `TEXT UNIQUE NOT NULL` | Machine key stored in `components.attributes[key]` (e.g. `hosting_model`, `criticality`) |
| `label` | `TEXT NOT NULL` | Display label |
| `description` | `TEXT NOT NULL DEFAULT ''` | Help text / tooltip |
| `field_type` | `TEXT NOT NULL` | `text` \| `textarea` \| `number` \| `checkbox` \| `select` \| `multiselect` \| `radio` \| `date` \| `url` |
| `options` | `JSONB NOT NULL DEFAULT '[]'` | Option list `[{ "value": "Cloud", "label": "Cloud", "color": "success" }]` for `select`, `multiselect`, `radio` |
| `default_value` | `JSONB NULL` | Optional default value |
| `is_heatmap_eligible` | `BOOLEAN NOT NULL DEFAULT false` | Automatically `true` for `select`, `radio`, `checkbox` |
| `created_at` / `updated_at` | `TIMESTAMPTZ` | Audit timestamps |

### 2.2 `attribute_assignments`
| Column | Type | Description |
| :--- | :--- | :--- |
| `attribute_id` | `UUID REFERENCES attribute_definitions(id) ON DELETE CASCADE` | Assigned attribute |
| `meta_type_key` | `TEXT REFERENCES meta_types(key) ON DELETE CASCADE` | Target element type (`Capability`, `Product`, `Application`, `SoftwareComponent`, `MicroComponent`, …) |
| `is_required` | `BOOLEAN NOT NULL DEFAULT false` | **Per-element required flag** |
| `section` | `TEXT NOT NULL DEFAULT 'General'` | Form section grouping |
| `sort_order` | `INT NOT NULL DEFAULT 0` | Display order within section |
| Primary Key | `(attribute_id, meta_type_key)` | |

---

## 3. API & Validation

- **Admin CRUD (`/api/v1/admin/attributes`):**
  - `GET /api/v1/admin/attributes` — List all attribute definitions with their `assignments[]`.
  - `POST /api/v1/admin/attributes` — Create attribute definition + initial assignments.
  - `PUT /api/v1/admin/attributes/{id}` — Update definition, options, and assignments (`is_required` per `meta_type_key`).
  - `DELETE /api/v1/admin/attributes/{id}` — Delete definition (historical `component_versions` snapshots remain intact).
- **Meta-Model Exposure:**
  - `GET /api/v1/metamodel` includes `attributes` per `meta_type` (with `is_required`, `field_type`, `options`, `section`, `sort_order`).
- **Write Validation (`POST` / `PUT /api/v1/components`):**
  - Enforces `is_required` fields for the component's `type`.
  - Validates option membership for `select`, `multiselect`, and `radio` types.
  - Returns `400 Bad Request` with clear validation message on violation.

---

## 4. Admin UI & Dynamic Form Rendering

- **Admin View (`/admin/attributes`):**
  - Attribute library table + create/edit editor with option builder (`value`, `label`, `color`) for `select`/`multiselect`/`radio`.
  - Assignment matrix for `Capability`, `Product`, `Application`, `SoftwareComponent`, `MicroComponent` (and other types) with **Assigned** and **Required (`is_required`)** toggles per element type.
- **Dynamic Form Component (`<DynamicAttributesForm>`):**
  - Embedded in both Create Fact Sheet (`InventoryView.vue`) and Fact Sheet Detail (`ComponentDetailView.vue`), rendering Onyx controls (`OnyxInput`, `OnyxTextarea`, `OnyxCheckbox`, radio/select controls) with required indicators.
- **Heatmap Synergy:**
  - Every `is_heatmap_eligible` attribute (`select`, `radio`, `checkbox`) is automatically selectable as a Heatmap dimension in the Capability Map & Treemap!
