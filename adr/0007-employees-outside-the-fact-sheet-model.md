# ADR-0007: Employees Are Stored Outside the Fact Sheet Model

- **Status:** Accepted
- **Date:** 2026-12-22
- **Related:** [ADR-0002](./0002-eam-arm-metamodel-and-versioning.md), [SPEC-0024](../spec/0024-teams-employees-and-org-chart.md)

## Context

SPEC-0024 adds employees, their teams and a reporting line. ADR-0002 stores all architecture objects as Fact Sheets with an immutable version history. Employee records are personal data: they must be removable without a trace, need no lifecycle phase or quality seal, and must not reach language models through the generic MCP tools.

## Options Considered

1. **Employee as a Fact Sheet type.** Reuses inventory, relations and import. The version history keeps deleted personal data, and every generic endpoint and MCP tool would expose it.
2. **Own tables (chosen).** Clear rules for deletion and access. Needs its own endpoints and screens.
3. **Extend `users`.** Rejected: employees do not need a login, and accounts have a different purpose and life cycle.

## Decision

1. Employees, locations, tags and organization roles get their own tables. `Team` remains a Fact Sheet, memberships and the team lead refer to it.
2. Employees are not versioned and are deleted permanently.
3. A user and an employee with the same email address are the same person. There is no stored link.
4. Rules such as the reporting line, uniqueness and import live in `internal/org` and work on a snapshot of the organization. Both stores only load the snapshot and save the differences in one transaction with a shared lock.

## Consequences

- One implementation of the rules serves form, bulk API and CSV import, for both stores.
- Every change loads the whole organization. This is fast for some thousand employees. Far larger organizations would need targeted queries.
- Changes to the organization run one after the other.
