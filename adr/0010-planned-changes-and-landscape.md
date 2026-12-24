# ADR-0010: The Future Landscape Is Calculated, Not Stored

- **Status:** Accepted
- **Date:** 2026-12-24
- **Related:** [SPEC-0025](../spec/0025-roadmap-and-scenarios.md), [ADR-0002](./0002-eam-arm-metamodel-and-versioning.md), [ADR-0009](./0009-shared-rows-and-email-outbox.md)

## Context

SPEC-0025 shows the landscape at a future date and compares scenarios. Capability map, diagrams, impact analysis and KPIs must give the same answer for the same date. Planning must never change live data.

## Options Considered

1. **Copy the landscape per scenario.** Simple to read, but a copy is outdated with the next change of live data, and merging it back is difficult.
2. **Versions with a validity period in the main tables.** One model for past and future, but every existing query would need a date.
3. **Store only differences and calculate the rest (chosen).**

## Decision

1. `planned_changes` holds one change of one asset at one date. It belongs to an initiative or to a scenario.
2. `internal/landscape` calculates phases, relations and attributes for a date from live data, lifecycle dates, open initiatives and optionally one scenario. It has no access to HTTP or to the database after loading.
3. All evaluations read through `landscape.View`, also for today. Relations outside their validity are therefore ignored everywhere.
4. New assets of a scenario have an ID with the prefix `draft:`. They exist only within the scenario until its approval.
5. Approval creates one initiative and the new Fact Sheets in one transaction with a lock. Live assets change only when a person marks a change as done.
6. A missed date never changes the lifecycle phase. PanoptiCore reports a deviation.

## Consequences

- A scenario always reflects current data. Entries whose asset changed are marked and must be confirmed before approval.
- Each request with a date loads the whole landscape. This takes well below two seconds with 2,000 assets. Much larger landscapes would need a cache.
- Relations with an end date in the past disappear from maps, diagrams and KPIs. The Fact Sheet still lists them.
