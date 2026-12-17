# SPEC-0004: Element Types (Subtypes) & Attribute Sets

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0004](../adr/0004-native-mcp-server.md)
- **Related Specs:** [Hierarchical Capability Maps](./0002-hierarchical-capability-maps.md), [Custom Attributes](./0003-custom-attributes.md)

---

## 1. Purpose

Allow administrators to define **Element Types (subtypes)** per base architecture level (`Capability`, `Product`, `Application`, `SoftwareComponent`, `MicroComponent`, and optional per `capability_level_number`), attach reusable **Attribute Sets** to base types or specific Element Types, and enforce **mandatory Element Type selection** when creating or updating Fact Sheets of a typed level.

Example: An `Application` of type **`Platform`** automatically receives the **`Platform Governance`** Attribute Set (e.g., `tenant_model` required, `hosting_model`, etc.), whereas a **`Standard`** Application receives only the base `Application` attributes.

---

## 2. Data Model (Migration `0003`)

1. **`element_types`:**
   - `id` (`UUID PRIMARY KEY`)
   - `meta_type_key` (`TEXT NOT NULL REFERENCES meta_types(key) ON DELETE CASCADE`)
   - `capability_level_number` (`INT NULL REFERENCES capability_levels(level_number) ON DELETE SET NULL`)
   - `key` (`TEXT NOT NULL`), `label` (`TEXT NOT NULL`), `description` (`TEXT`), `color_token` (`TEXT`)
   - `UNIQUE (meta_type_key, key)`
2. **`components.element_type_id`:**
   - `UUID NULL REFERENCES element_types(id) ON DELETE SET NULL`
   - **Mandatory Rule:** Whenever at least one `element_type` is configured for a component's `meta_type` (and matching `capability_level_number` if specified), `element_type_id` MUST be set and belong to that `meta_type`.
3. **`attribute_sets` & `attribute_set_items`:**
   - `attribute_sets`: `id`, `key` (`UNIQUE`), `label`, `description`
   - `attribute_set_items`: `(attribute_set_id, attribute_id)` with `is_required BOOLEAN`, `sort_order INT`
4. **`element_type_attribute_sets`:**
   - Attaches an `attribute_set` either to an entire `meta_type_key` (inherited by all subtypes) or to a specific `element_type_id` (applied only when that subtype is selected).

---

## 3. Effective Attribute Resolution & Validation

For a component `(meta_type_key, element_type_id)`:
1. Start with direct `attribute_assignments` for `meta_type_key`.
2. Merge all `attribute_set_items` from `attribute_sets` attached to `meta_type_key`.
3. Merge all `attribute_set_items` from `attribute_sets` attached to `element_type_id`.
4. On duplicate `attribute_id`, `is_required` is combined with logical OR (`true` wins).

Both the Go backend (`POST`/`PUT /api/v1/components`) and the Vue `<DynamicAttributesForm>` use this exact resolution algorithm so switching the Element Type in the UI immediately updates visible sections and required markers.

---

## 4. Admin API & UI

- **API (`/api/v1/admin`):**
  - `GET / POST / PUT / DELETE /api/v1/admin/element-types`
  - `GET / POST / PUT / DELETE /api/v1/admin/attribute-sets`
  - Exposed read-only inside `GET /api/v1/metamodel` (`element_types[]`, `attribute_sets[]`).
- **Admin UI (`/admin`):**
  - Tab **Element Types**: create/edit/delete types per `meta_type_key` (and optional `capability_level_number`).
  - Tab **Attribute Sets**: group `attribute_definitions` into sets with per-item `is_required` flags and attach sets to `meta_types` or specific `element_types`.
