# Roadmap & Scenarios

The **Roadmap** page shows how the landscape develops: when assets are introduced, phased out or replaced, by which initiative, and which conflicts result.

## Lifecycle Dates

Each Fact Sheet of the types Application, Product, Service, SoftwareComponent, MicroComponent, ITComponent and DataObject has dates for its lifecycle phases in the tab *Overview*. All are optional and must be in ascending order.

A date never changes the lifecycle phase by itself. If a date has passed and the phase is still earlier, PanoptiCore shows a **deviation** and creates a task for the owner. Confirm the new phase or move the date.

## Timeline

- One row per asset with a bar for each phase. A diamond marks a planned change, a line leads to the successor.
- Group by domain, capability, product or initiative, filter by type, name, changes, deviations or conflicts, and zoom by quarter or year.
- *Table* shows the same data as text. It is the default on narrow screens.
- *Export SVG* saves the visible timeline.

## Initiatives & Planned Changes

An **initiative** is a program or project with status, start, end and owner. Projects can belong to a program. Open its tab *Roadmap* to plan changes:

| Kind | Effect at the date |
| :--- | :--- |
| **Introduce** | The asset becomes active |
| **Change** | Attributes change or relations end |
| **Replace** | The asset is retired, one or more successors are active |
| **Retire** | The asset is retired |

- The date must lie within the initiative. Only one open initiative can retire an asset.
- **Mark as done** applies the change to the Fact Sheets. For a replacement you select which relations move to the successor.
- Changes of a stopped initiative have no effect.

PanoptiCore reports **conflicts**, but does not block them: an asset still depends on one that is retired earlier, a capability loses its last application, a successor becomes active too late, or an initiative depends on one that ends later.

## Landscape at a Date

Capability map, ARM diagrams and impact analysis have a date selector. After choosing a future date, a bar shows the date and the number of new, changed and retired assets, and new or changed assets are highlighted. The date is part of the URL. *Back to today* ends the view.

Relations outside their validity no longer count, also not today. The Fact Sheet still lists them as *future* or *expired*.

## Scenarios

A scenario is a variant of the future that never changes live data. It contains planned changes and additionally new assets, new relations and changed attributes. It is calculated from live data, all open initiatives and its own changes.

1. **Create** a scenario with a target date, or copy an existing one. Invite others to edit it.
2. **Compare** two to four landscapes: today, all open initiatives and scenarios. The comparison shows applications, introduced and retired assets, KPIs, capabilities without application, conflicts and applications without vendor support.
3. **Submit** it for review. It is then read-only and visible to everybody. Drafts are visible to owner, editors, Architects and Admins only.
4. An Architect **approves** or **rejects** it. Approval creates one initiative with all changes, and Fact Sheets in the phase *Plan* for new assets.

If an asset was changed in the meantime, its entry is marked as *outdated*. Check and confirm it before approval.
