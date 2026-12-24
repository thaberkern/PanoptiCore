# SPEC-0025: Roadmap, Initiatives & Scenarios

- **Status:** Implemented (v0.21.0)
- **Related ADRs:** [ADR-0010](../adr/0010-planned-changes-and-landscape.md), [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0005](../adr/0005-graph-visualization-vue-flow.md)
- **Related Specs:** [SPEC-0001](./0001-arm-diagram-auto-generation.md), [SPEC-0007](./0007-advanced-inventory-filters.md), [SPEC-0010](./0010-data-driven-eam-kpis.md), [SPEC-0018](./0018-quality-seal-and-asset-ownership.md), [SPEC-0026](./0026-technology-risk.md), [SPEC-0027](./0027-surveys-and-tasks.md)

---

## 1. Purpose & Scope

PanoptiCore shows the landscape as it is today. This spec adds the future: when an asset is introduced or retired, which initiative changes it, what replaces it, and how alternative target landscapes compare.

It is delivered in two stages. Stage 1 is useful without stage 2.

| Stage | Content |
| :--- | :--- |
| **1 – Roadmap** | Lifecycle dates, initiatives with planned changes and successors, timeline, landscape at a date |
| **2 – Scenarios** | Alternative plans without effect on live data, comparison, approval |

**Out of scope:** project management (tasks, sprints, effort, resource planning), budgets and cost calculation, approval workflows with several steps, synchronization with Jira or a portfolio tool, automatic optimization.

### 1.1 Decisions

| Topic | Decision |
| :--- | :--- |
| Initiative | New Fact Sheet type `Initiative`, so owner, versions, relations, filters and API exist from the start |
| Lifecycle phase | Stays the confirmed current state. A planned date never changes it automatically, a missed date is shown as a deviation |
| Planned change | Own record with type, asset, date and optional successor, not free text |
| Scenario | Stores only the differences to live data, not a copy of the landscape |
| Approval | Turns a scenario into an initiative with planned changes. Live assets change only when someone confirms the change |

### 1.2 Current State

1. `lifecycle_phase` has the values `Plan`, `PhaseIn`, `Active`, `PhaseOut`, `EndOfLife`.
2. `lifecycle_dates` exists in the database and API as a free key-value map. Keys are not defined and the UI does not show it.
3. Relations have `valid_from` and `valid_to`. The UI can set them, but diagrams, capability maps, impact analysis and KPIs ignore them.
4. The version history answers what the data looked like in the past. There is no view of the future.

---

## 2. Terms

| Term | Meaning |
| :--- | :--- |
| **Planned change** | Introduction, change, replacement or retirement of one asset at a date |
| **Initiative** | Project or program that bundles planned changes |
| **Successor** | Asset that takes over from a retired one |
| **Effective phase** | Phase an asset has at a chosen date according to its lifecycle dates and planned changes |
| **Scenario** | Named set of differences to the live landscape, for example *Replace ERP by 2028* |

---

## 3. Stage 1: Roadmap

### 3.1 Lifecycle Dates

- `lifecycle_dates` gets the defined keys `plan`, `phase_in`, `active`, `phase_out` and `end_of_life` with ISO dates. All are optional and must be in ascending order.
- Existing entries with other keys or invalid dates remain stored and are listed in the migration log. They are not used and can be cleaned up in the Fact Sheet.
- The Fact Sheet shows the dates next to the lifecycle phase.
- **Deviation:** If a date has passed and `lifecycle_phase` is still earlier, the asset is marked, for example *Should have been retired since 30.06.2027*. The owner confirms the new phase or moves the date. Both create a version as usual.

### 3.2 Initiatives

- Meta type `Initiative` with element types `Program` and `Project`. A project can have a program as parent.
- **Fields:** name, description, owner, status (`Idea`, `Planned`, `Running`, `Completed`, `Stopped`), start and end date, responsible team.
- Relations: `IMPROVES_CAPABILITY` (Initiative → Capability) and `DEPENDS_ON_INITIATIVE` (Initiative → Initiative).
- Initiatives have no lifecycle phase in the UI, no BOM and no Quality Seal, and do not appear in ARM diagrams. Existing KPIs count them only if their filter names the type.

### 3.3 Planned Changes

| Kind | Required | Effect at the date |
| :--- | :--- | :--- |
| `introduce` | Asset in phase `Plan` | Asset becomes active |
| `change` | Asset, description | No effect on the phase |
| `replace` | Asset, at least one successor | Asset is retired, successors are active |
| `retire` | Asset | Asset is retired |

- A change belongs to exactly one initiative. The date must lie within the initiative if start and end are set.
- An asset can be retired by one open initiative only. A second one is rejected and names the first.
- *Mark as done* sets the lifecycle phase and date of the asset and creates a version with the initiative as change reason. For `replace`, the dialog lists the relations of the old asset. The user selects which ones move to the successor.
- Stopping an initiative keeps its changes but removes their effect.
- The Fact Sheet of an asset shows its planned changes, predecessors and successors.

### 3.4 Conflicts

PanoptiCore reports, but does not block:

- An active asset still depends on an asset that is retired earlier (`DEPENDS_ON_APP`, `CONSUMES_SERVICE`, `RUNS_ON`).
- A capability has no active application at a date, although it has one today.
- A successor becomes active after its predecessor is retired.
- An initiative depends on another one that ends later.

### 3.5 Landscape at a Date

- Capability map, ARM diagrams and impact analysis get a date selector with *Today* as default. The chosen date is part of the URL and clearly visible, and a click returns to today.
- The landscape contains assets whose effective phase at the date is `PhaseIn`, `Active` or `PhaseOut` and relations that are valid then. Added, changed and retired assets can be highlighted against today.
- Only future dates are supported. Past states remain in the version history.
- **Change of behavior:** Relations outside their validity are no longer counted today either. The Fact Sheet still lists them, marked as *future* or *expired*.

---

## 4. Stage 2: Scenarios

### 4.1 Content

- A scenario has a name, description, target date, owner and status (`Draft`, `In review`, `Approved`, `Rejected`).
- It contains the planned changes from section 3.3 and additionally:
  - new assets that exist only in the scenario
  - added and removed relations
  - changed attribute values
- The landscape of a scenario is live data plus open initiatives plus its own differences, calculated for a date. This way it always reflects current data.
- **Outdated:** If an asset touched by the scenario was changed or deleted in live data, the affected entry is marked and must be confirmed again before approval.
- Scenarios can be copied to work out variants.

### 4.2 Comparison

Two to four columns: today, today plus open initiatives, and scenarios. For each column:

- number of applications, introduced and retired assets
- KPI values from [SPEC-0010](./0010-data-driven-eam-kpis.md), calculated on that landscape and not saved as snapshots
- capabilities without application support
- conflicts from section 3.4
- end-of-support risk, if [SPEC-0026](./0026-technology-risk.md) is implemented

Capability map and ARM diagrams can show a scenario with differences highlighted.

### 4.3 Approval

- An Architect approves a scenario. This creates one initiative with its planned changes and Fact Sheets in phase `Plan` for new assets.
- New relations are stored with `valid_from`, removed relations and changed values become `change` entries that are confirmed later.
- Everything is created in one transaction. The scenario becomes read-only and links to the initiative.

---

## 5. Roles

| Action | Role |
| :--- | :--- |
| View roadmap, landscape at a date and scenarios in review or approved | Viewer+ |
| Create and edit initiatives, planned changes and own scenarios, mark changes as done | Contributor+ |
| Delete initiatives, approve or reject scenarios | Architect+ |

Drafts are visible to their owner, to people invited to edit, and to Architects.

---

## 6. Data Model

| Table | Columns |
| :--- | :--- |
| `planned_changes` | `id`, `initiative_id` or `scenario_id` (exactly one), `kind`, `component_id` or `draft_key`, `effective_date`, `description`, `payload` (JSONB), `base_version`, `done_at`, `done_by`, `version` |
| `planned_change_successors` | `change_id`, `component_id` or `draft_key` |
| `scenarios` | `id`, `name`, `description`, `target_date`, `owner_user_id`, `status`, `initiative_id`, `version`, timestamps |
| `scenario_editors` | `scenario_id`, `user_id` |

- `payload` holds the values of new assets, relations and changed attributes. Its schema is checked per kind.
- Initiatives are rows in `components`. Start, end and status are attributes of the type.
- A package `internal/landscape` calculates the landscape for a date and optional scenario. Diagrams, capability map, impact analysis and KPIs receive their data from it instead of loading components and relations themselves.
- The migration is idempotent and also adds the new meta and relation types to existing databases. `PostgresStore` and `MemoryStore` get the same methods.

---

## 7. API

| Endpoint | Role | Purpose |
| :--- | :--- | :--- |
| `GET /api/v1/roadmap?from=&to=&type=&domain=&capability=&initiative=` | Viewer+ | Assets and initiatives with dates, changes and conflicts |
| `GET`, `POST /api/v1/initiatives/{id}/changes` | Viewer+ / Contributor+ | Planned changes |
| `PATCH`, `DELETE /api/v1/planned-changes/{id}` | Contributor+ | Edit, with `If-Match` |
| `POST /api/v1/planned-changes/{id}/complete` | Contributor+ | Mark as done, with the relations to move |
| `GET`, `POST /api/v1/scenarios`, `GET`, `PATCH`, `DELETE /api/v1/scenarios/{id}` | see section 5 | Stage 2 |
| `POST /api/v1/scenarios/{id}/approve` | Architect+ | Stage 2 |
| `GET /api/v1/scenarios/compare?ids=&date=` | Viewer+ | Stage 2 |

- Existing read endpoints for capability map, diagrams and impact analysis accept `at=YYYY-MM-DD` and in stage 2 `scenario=`.
- MCP gets the read tool `get_roadmap`. Existing tools accept `at`. Scenarios cannot be approved through MCP.

---

## 8. UI

- **Roadmap** (`/roadmap`) in the sidebar group *Workspace* with the tabs *Timeline*, *Initiatives* and in stage 2 *Scenarios*.
- **Timeline:** rows grouped by domain, capability, product or initiative, bars per lifecycle phase, markers for changes and lines to successors. Zoom by quarter and year, filters as in the inventory, SVG export.
- The same data is available as a table, which is the default on narrow screens and the alternative for keyboard and screen readers.
- Fact Sheet: lifecycle dates in *Overview*, new tab *Roadmap* with changes, predecessors and successors.
- Dashboard: number of deviations and conflicts with a link to the filtered list.
- All texts in DE and EN.

---

## 9. Implementation Steps

**Stage 1**

1. ADR: planned changes and landscape calculation. Migration, domain model, both stores.
2. `internal/landscape`, validity of relations in all evaluations, parameter `at`.
3. Lifecycle dates and deviations in API and Fact Sheet.
4. Initiatives, planned changes, completion and conflicts.
5. UI: timeline, table, Fact Sheet tab, date selector.

**Stage 2**

6. Scenarios with differences and detection of outdated entries.
7. Comparison including KPIs.
8. Approval and highlighting in map and diagrams.

Each stage ends with guides, changelog and its own release.

---

## 10. Acceptance Criteria

- An application with `phase_out` and `end_of_life` appears with both phases on the timeline and is missing in the capability map one day after `end_of_life`.
- A missed date does not change the lifecycle phase, but is shown as a deviation.
- Completing a `replace` change moves exactly the selected relations and creates versions for all affected assets, or changes nothing if an error occurs.
- Retiring a platform before the applications that run on it is reported as a conflict.
- Without a date, all evaluations return the same result as before, except for relations outside their validity.
- Editing a scenario never changes live data, KPIs or search results.
- Approving a scenario twice or in parallel creates only one initiative.
- The timeline with 1,000 assets and the comparison of three scenarios with 2,000 assets each appear within two seconds.
- Role tests cover all new endpoints. Unit, integration and frontend checks pass.

---

## 11. Deviations in the Implementation

- Lifecycle dates with other keys or invalid values are shown in the Fact Sheet instead of the migration log, because the people who can correct them see them there.
- `change` can also carry new attribute values and relations that end. *Mark as done* applies them.
- Only applications, products, services, components, IT components and data objects can be introduced, replaced or retired. Other types except `Initiative` allow `change`.
- Additional endpoints: `GET /roadmap/summary`, `GET /components/{id}/roadmap`, `GET /landscape/changes` and `POST /scenarios/{id}/changes`. `compare` accepts `today` and `initiatives` as IDs.
- A deviation also creates a task for the owner (SPEC-0027).
