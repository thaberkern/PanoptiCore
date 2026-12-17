# SPEC-0007: Advanced Inventory Filters (Boolean Rule Builder, Saved Views & URL Sharing)

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0004](../adr/0004-native-mcp-server.md)
- **Related Specs:** [Custom Attributes](./0003-custom-attributes.md), [Element Types & Attribute Sets](./0004-element-types-and-attribute-sets.md), [Hierarchical Capability Maps](./0002-hierarchical-capability-maps.md)

---

## 1. Purpose

Provide a reusable, Onyx-based **Advanced Filter** capability across all inventory-rendering views (**Inventory** and **Capability Map**), enabling users to combine fixed Fact Sheet fields and arbitrary admin-defined **Custom Attributes** with boolean **`AND` / `OR`** logic, share active filters via URL, and save personal or team-shared named filter presets.

---

## 2. Filter Query Model (Flat `AND` / `OR` List)

```json
{
  "combinator": "AND",
  "rules": [
    { "field": "type", "operator": "eq", "value": "Application" },
    { "field": "attr:hosting_model", "operator": "in", "value": ["Cloud", "SaaS"] },
    { "field": "lifecycle_phase", "operator": "neq", "value": "EndOfLife" },
    { "field": "attr:gdpr_relevant", "operator": "eq", "value": true }
  ]
}
```

### 2.1 Combinator
- `"AND"` (all rules must match) or `"OR"` (at least one rule must match).
- Per-rule negation is supported via `neq`, `not_in`, `not_contains`, and `is_empty`.

### 2.2 Supported Fields (Dynamically Driven by `/api/v1/metamodel`)
- **Fixed Fields:** `type`, `element_type_id`, `name`, `description`, `lifecycle_phase`, `tags`, `version`.
- **Custom Attributes (`attr:<key>`):** Every `attribute_definition` configured in Admin (`text`, `textarea`, `number`, `checkbox`, `select`, `multiselect`, `radio`, `date`, `url`).

### 2.3 Type-Aware Operators
| Field Category | Supported Operators | Value Control |
| :--- | :--- | :--- |
| `select`, `radio`, `type`, `element_type_id`, `lifecycle_phase` | `eq`, `neq`, `in`, `not_in`, `is_empty`, `is_not_empty` | Single/multi option selector populated from Meta-Model |
| `text`, `textarea`, `url`, `name`, `description` | `contains`, `not_contains`, `eq`, `neq`, `is_empty`, `is_not_empty` | Text input |
| `number`, `date` | `eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `is_empty`, `is_not_empty` | Number / Date input |
| `checkbox` | `eq` | Boolean (`true` / `false`) |
| `tags`, `multiselect` | `contains`, `not_contains`, `is_empty`, `is_not_empty` | Tag / Option selector |

---

## 3. Backend Query Engine, Persistence & MCP

### 3.1 Structured Query Endpoints
- **`POST /api/v1/components/query`**
  - Request: `{ "query": "optional full-text", "filter": { "combinator": "AND"|"OR", "rules": [...] }, "limit": 50, "offset": 0 }`
  - Response: `ComponentPage` (`items`, `total`, `limit`, `offset`).
  - **SQL Safety:** Fixed columns use parameterized `$N` placeholders; `attr:<key>` keys are strictly validated against allowed identifier characters / `attribute_definitions` and queried via parameterized PostgreSQL `JSONB` operators (`attributes->>$N`, `jsonb_array_elements_text`).
  - Full parity in both `PostgresStore` and `MemoryStore`.
- **Capability Map Integration (`POST /api/v1/capabilities/analytics`):**
  - Accepts the same `filter` object to filter rolled-up Applications & Products across all 4 Capability Map views (Nested Box, Treemap Heatmap, Hierarchical List, Vue Flow Graph).

### 3.2 Saved Filter Presets (Migration `0005_saved_filters`)
- Table `saved_filters`:
  - `id UUID PRIMARY KEY`
  - `name TEXT NOT NULL`
  - `scope TEXT NOT NULL` (`inventory` | `capabilities`)
  - `owner_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE`
  - `is_shared BOOLEAN NOT NULL DEFAULT false`
  - `filter JSONB NOT NULL`
  - `created_at`, `updated_at TIMESTAMPTZ`
- REST Endpoints:
  - `GET /api/v1/filters?scope=inventory|capabilities` (returns user's own filters + `is_shared = true` team filters)
  - `POST /api/v1/filters` (create/update saved filter)
  - `DELETE /api/v1/filters/{id}` (owner or Admin only)

### 3.3 Native MCP Tool
- Add `query_components(combinator, rules[], query?, limit?)` to `/mcp` and document it in `docs/mcp.md`.

---

## 4. Frontend UX (`<AdvancedFilterBar>`)

Reusable component embedded in `InventoryView.vue` and `CapabilityMapView.vue`:
1. **Active Filter Chips:** Displays every active rule as a removable chip (`×`) above the inventory, plus a *"Reset all"* button.
2. **Collapsible Visual Rule Builder:**
   - Global **`AND` / `OR`** toggle.
   - Rule rows: **Field** (grouped: *Standard Fields* / *Custom Attributes*) → **Operator** → **Typed Value Control** → **Remove**.
   - **`+ Add Condition`** button.
3. **URL-Shareable State:** Serializes the active filter into the `?filter=...` URL query parameter so links, bookmarks, and browser reloads preserve the exact filtered view.
4. **Saved Presets:** Dropdown to apply personal or team-shared filters, plus *"Save current filter"* modal/inline form with a *"Share with team"* checkbox.
