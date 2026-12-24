# Admin Configuration Guide

Users with the **`Admin`** role access the administration workspace at **`/admin`**. Architects see only *KPIs & targets* there. All meta-model changes take effect immediately across the Web UI, REST API, and MCP server.

The tabs **Users**, **Organization**, **Metamodel**, **Governance**, and **Data** group the settings; the switch below the tabs selects a section. Each section has its own deep link (`/admin?section=<key>`, e.g. `/admin?section=kpis`). New entries and edits open in a dialog; deletions always ask for confirmation.

## Users & Roles

Under **Admin → Users** (`?section=users`), available with `AUTH_PROVIDER=local`:

![Admin users](/images/admin-users.png)
- **Create:** Enter name, email and role. PanoptiCore shows a one-time password once; hand it over to the user. It expires after 7 days and must be replaced at the first login.
- **Edit:** Change name and role. The email is fixed because the version history refers to it. A new role applies with the user's next request.
- **Reset password:** Ends all sessions of the user and shows a new one-time password. Optionally revokes the user's API tokens.
- **Deactivate:** Blocks sign-in, sessions and API tokens at once. Ownership and history stay; affected Fact Sheets show the owner as *inactive* and count as Fact Sheets without owner in KPIs. The number in the *Fact Sheets* column opens them in the inventory.
- **Reactivate:** Restores the account with a new one-time password. Revoked API tokens stay revoked.

You cannot deactivate yourself or change your own role, and at least one active admin always remains. The permissions of each role are listed in the [User Guide](/user-guide/#roles-permissions). To recover a lost admin account, see the [Operator Guide](/operator-guide/#recovering-admin-access).

## Organization

Under **Admin → Organization** you maintain the lists for [employees](/user-guide/organization):

![Admin locations](/images/admin-locations.png)
- **Tags** (`?section=org-tags`): Skills or job profiles such as `SoftwareEngineer`.
- **Locations** (`?section=org-locations`): Name, city and country. The country filter uses the country of the location.
- **Roles** (`?section=org-roles`): Free names for the line organization such as *Head of Department*. The sort order determines the position among people with the same supervisor. These roles grant no permissions in PanoptiCore.

Names are unique, and renaming applies everywhere. An entry can be deleted only when no employee uses it. Create the entries before you import employees, because unknown names are reported as errors.

## 1. Capability Levels & Reordering

Under **Admin → Capability Levels** (`?section=levels`):

![Admin capability levels](/images/admin-capability-levels.png)
- Define hierarchical levels (`L1`, `L2`, `L3`, ... `LX`) with custom labels and descriptions.
- **Reorder Levels:** Drag and drop rows or use the **Move Up / Move Down** icon buttons. PanoptiCore atomically updates level positions (`PUT /api/v1/admin/capability-levels/reorder`) and remaps `attributes.level_number` on assigned Capabilities.

## 2. Element Types & Attribute Sets

Under **Admin → Element Types** (`?section=element-types`) and **Admin → Attribute Sets** (`?section=attribute-sets`):

![Admin element types](/images/admin-element-types.png)
- **Element Types:** Configure mandatory subtypes per meta-model level (e.g., `Application → Platform`, `Application → SaaS`, `Capability → Business Capability`).
- **Attribute Sets:** Group reusable attributes and attach them to base levels or specific Element Types.

## 3. Custom Attributes

Under **Admin → Custom Attributes** (`?section=attributes`):

![Admin custom attributes](/images/admin-attributes.png)
- Create typed attributes (`text`, `number`, `boolean`, `select`, `multi_select`, `radio`, `checkbox`, `date`, `url`).
- Assign attributes to meta-types or Element Types and toggle **`is_required`** and **Heatmap Eligibility**.
- Fact Sheet forms (`DynamicAttributesForm`) update live as soon as attributes or Element Types change.

## 4. 4-Phase CSV Import Wizard

Under **Admin → CSV Import** (`?section=csv-import`):

![CSV import wizard, step 1](/images/admin-csv-import-wizard.png)
1. **Upload:** Upload `.csv` files (automatic delimiter & UTF-8 BOM detection). Capability hierarchies can use **One column per level** (L1/L2/L3) or a **Column with parent**.
2. **Column Mapping:** Map CSV headers to core fields, `level_number`, or `attr:<key>`.
3. **Value Mapping:** Inspect distinct CSV values with occurrence counts, use smart DE/EN auto-matching (`Aktiv → Active`, `Ja → true`, `L1 → 1`), and map values to valid PanoptiCore options.
4. **Dry-Run & Import:** Preview validation errors, choose whether to update or skip existing entries, and save reusable **Import Templates**.

## 5. Data-Driven EAM KPIs & Targets

Under **Admin → KPIs & targets** (`?section=kpis`):

![Admin KPIs and targets](/images/admin-kpis.png)
- Create declarative KPIs (`ratio_pct`, `count`, `number_agg`) using the visual rule builder and `meta:` governance predicates (`meta:has_owner`, `meta:attributes_complete`, `meta:has_relation`, `meta:updated_within_days`, `meta:quality_seal_valid`).
- Configure **Global** or **Scoped** target values (`capability`, `domain`, `team`) and traffic-light thresholds (`On Target`, `Warning`, `Off Target`).
- KPIs appear on the **Dashboard Scorecard** (Scorecard and Landscape Heatmap) and are snapshotted periodically (`KPI_SNAPSHOT_INTERVAL`).

## 6. ADR Types

Under **Admin → ADR types** (`?section=adr-types`):

![Admin ADR types](/images/admin-adr-types.png)
- Customize seeded ADR types (`nygard_adr`, `madr`, `architecture_waiver`) or add new ones with custom `extra_sections` and `custom_fields`.

## 7. Technology Sources

Under **Admin → Data → Technology sources** (`?section=tech-sources`) you configure the data for the [technology risk](/user-guide/technology-risk). Both sources are off by default:

- **Support dates** from endoflife.date: PanoptiCore downloads the whole catalog once a day. No inventory data is sent.
- **Vulnerabilities** from OSV: PanoptiCore sends the names and versions of the packages in your SBOMs. Clarify this before you switch the source on.
- **Upload:** Without internet access, upload the file `https://endoflife.date/api/v1/products/full/`.
- **Medium level:** Number of months before the end of support.

If a new catalog is much smaller than the current one, PanoptiCore keeps the current one and asks for your confirmation. A source is marked as outdated after 14 days without an update.

## 8. Undelivered Emails

**Admin → Data → Email delivery** (`?section=emails`) lists emails that could not be delivered, with the last error. PanoptiCore repeats them by itself with growing intervals; *Send again* starts all of them at once.

## 9. Quality Seal Intervals

Under **Admin → Quality Seal** (`?section=quality-seal`):

![Admin quality seal settings](/images/admin-quality-seal.png)
- Configure global `default_interval_days` (default: `180` days) and `reminder_lead_days` (default: `14` days).
- Set a validity per element type or capability level (leave empty to inherit the global default); PanoptiCore immediately recalculates `quality_seal_expires_at`.
