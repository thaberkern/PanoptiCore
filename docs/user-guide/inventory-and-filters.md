# Inventory & Advanced Filters

The **Inventory** view (`/inventory`) is the central catalog for all EAM Fact Sheets (`Domain`, `Capability`, `Product`, `Application`, `Service`, `SoftwareComponent`, `MicroComponent`, `DataObject`, `Team`, `ITComponent`).

## List vs. Hierarchy Tree Mode

![Inventory list view](/images/inventory-list.png)

Use the **List / Tree toggle** in the page header:
- **List Mode:** Server-side sorted table with cursor-based **Infinite Scroll** capable of browsing >30,000 artifacts smoothly.
- **Tree Mode:** Lazy-loaded parent-child hierarchy (`Domain` → `Product` → `Application` → `SoftwareComponent` → `MicroComponent`, or `Capability` L1 → LX).

![Inventory tree mode](/images/inventory-tree.png)

## Configurable Columns

Click the **Columns** icon button next to the List / Tree toggle to show, hide, or reorder columns per user (stored as your personal preference). Administrators can define the global default column layout.

Available columns include:
- Core fields: `Name`, `Type`, `Element Type`, `Lifecycle Phase`, `Tags`, `Updated At`
- Governance fields: `Owner` (`owner_user_id`), `Quality Seal` (`valid` / `unverified` / `broken`)
- Custom Attributes: Any admin-defined attribute (`attr:<key>`)

## Advanced Boolean Filter Builder

Click **Filter** to open the visual **AND / OR Rule Builder**:

![Advanced filter rule builder in the inventory](/images/inventory-advanced-filters.png)

1. Combine conditions using `AND` or `OR`.
2. Filter on:
   - **Fixed fields:** `type`, `element_type_id`, `name`, `description`, `lifecycle_phase`, `tags`, `owner_user_id`, `quality_seal_status`, `quality_seal_expires_at`
   - **Custom attributes:** `attr:<key>` (with operators `eq`, `neq`, `in`, `contains`, `gt`, `lt`, `is_empty`, `is_not_empty`)
   - **Software BOM:** `bom:name`, `bom:package`, `bom:vendor`, `bom:license` with SemVer operators
3. **Save Presets:** Store frequently used filter combinations as personal or shared **Saved Filters**.
4. **Apply:** Conditions take effect with **Apply filter**; active conditions appear as removable chips.
5. **URL Sharing:** Active filter rules are synchronized to the browser URL so you can bookmark or share exact views with colleagues.

## Fact Sheet Detail & Versioning

Clicking any row opens its **Fact Sheet** (`/inventory/:id`) with dedicated tabs. The open tab is part of the URL (`?tab=`), and leaving with unsaved changes asks for confirmation:

![Fact Sheet overview with master data, quality seal and metadata](/images/fact-sheet-overview.png)
- **Overview & Attributes:** Core metadata, `Element Type`, dynamic `Attribute Sets`, and `Owner` / `Quality Seal` panel.
- **Relations:** Bidirectional smart-label relation picker with inline Quick-Create and optional validity metadata.
- **Impact Analysis:** N-hop upstream (consumers) and downstream (dependencies) tables.
- **SBOM:** Software Bill of Materials entries and CycloneDX/SPDX import (on `Application` / `SoftwareComponent` / `MicroComponent`).
- **ADRs:** Linked Architecture Decision Records with optional child-asset rollup.
- **History:** Immutable `component_versions` audit log showing every change, author, timestamp, and `change_reason`.
