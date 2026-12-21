# Admin Configuration Guide

Users with the **`Admin`** role access the administration workspace at **`/admin`**. All meta-model changes take effect immediately across the Web UI, REST API, and MCP server.

## 1. Capability Levels & Reordering

Under **Admin → Capability Levels**:
- Define hierarchical levels (`L1`, `L2`, `L3`, ... `LX`) with custom labels and descriptions.
- **Reorder Levels:** Drag and drop rows or use the **Move Up / Move Down** icon buttons. PanoptiCore atomically updates level positions (`PUT /api/v1/admin/capability-levels/reorder`) and remaps `attributes.level_number` on assigned Capabilities.

## 2. Element Types & Attribute Sets

Under **Admin → Element Types & Attribute Sets**:
- **Element Types:** Configure mandatory subtypes per meta-model level (e.g., `Application → Platform`, `Application → SaaS`, `Capability → Business Capability`).
- **Attribute Sets:** Group reusable attributes and attach them to base levels or specific Element Types.

## 3. Custom Attributes

Under **Admin → Custom Attributes**:
- Create typed attributes (`text`, `number`, `boolean`, `select`, `multi_select`, `radio`, `checkbox`, `date`, `url`).
- Assign attributes to meta-types or Element Types and toggle **`is_required`** and **Heatmap Eligibility**.
- Fact Sheet forms (`DynamicAttributesForm`) update live as soon as attributes or Element Types change.

## 4. 4-Phase CSV Import Wizard

Under **Admin → CSV Import**:
1. **Upload:** Upload `.csv` files (automatic delimiter & UTF-8 BOM detection). Supports **Capability Map Wide** (L1/L2/L3 columns) and **Parent-Ref** hierarchies.
2. **Column Mapping:** Map CSV headers to core fields, `level_number`, or `attr:<key>`.
3. **Value Mapping:** Inspect distinct CSV values with occurrence counts, use smart DE/EN auto-matching (`Aktiv → Active`, `Ja → true`, `L1 → 1`), and map values to valid PanoptiCore options.
4. **Dry-Run & Import:** Preview validation errors, choose `Upsert` or `Skip` strategy, and save reusable **Import Templates**.

## 5. Data-Driven EAM KPIs & Targets

Under **Admin → KPIs**:
- Create declarative KPIs (`ratio_pct`, `count`, `number_agg`) using the visual rule builder and `meta:` governance predicates (`meta:has_owner`, `meta:attributes_complete`, `meta:has_relation`, `meta:updated_within_days`, `meta:quality_seal_valid`).
- Configure **Global** or **Scoped** target values (`capability`, `domain`, `team`) and traffic-light thresholds (`On Target`, `Warning`, `Off Target`).
- KPIs appear on the **Dashboard Scorecard** (Rows, Heatmap, and Landscape Drilldown) and are snapshotted periodically (`KPI_SNAPSHOT_INTERVAL`).

## 6. ADR Types

Under **Admin → ADR Types**:
- Customize seeded ADR types (`nygard_adr`, `madr`, `architecture_waiver`) or add new ones with custom `extra_sections` and `custom_fields`.

## 7. Quality Seal Intervals

Under **Admin → Quality Seal**:
- Configure global `default_interval_days` (default: `180` days) and `reminder_lead_days` (default: `14` days).
- Set per-asset `quality_seal_interval_days` overrides for any asset from `Application` upwards; PanoptiCore immediately recalculates `quality_seal_expires_at`.
