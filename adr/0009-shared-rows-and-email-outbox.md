# ADR-0009: Shared Row Store and Email Outbox

- **Status:** Accepted
- **Date:** 2026-12-24
- **Related:** [SPEC-0026](../spec/0026-technology-risk.md), [SPEC-0027](../spec/0027-surveys-and-tasks.md), [SPEC-0025](../spec/0025-roadmap-and-scenarios.md)

## Context

Three specifications add about twenty tables. The usual way needs a method per table and operation in `PostgresStore` and `MemoryStore`, and rules implemented twice. In addition, answers, Fact Sheets, tasks and emails must be saved together or not at all, and no email may be sent twice after a restart or with several instances.

## Options Considered

1. **Methods per table in both stores.** Familiar, but several thousand lines of repeated code.
2. **Object-relational library.** A new dependency next to `pgx`, and no help for `MemoryStore`.
3. **Small generic row store (chosen).**

## Decision

1. A `Row` is a struct whose JSON fields are named like the columns of its table. `internal/store/rows*.go` loads, saves and deletes rows for both stores. Table names come from code only, values are always parameters.
2. `Repository.InTx` runs several operations, including changes of Fact Sheets, in one transaction. A named lock can serialize it.
3. Rules live in the packages `internal/tech`, `internal/tasks`, `internal/survey` and `internal/roadmap` and exist once.
4. Emails are written to `email_outbox` in the same transaction. A unique `dedupe_key` prevents duplicates. A background job sends them, repeats failures with growing delay and deletes sent emails after 30 days.
5. Existing tables keep their methods. Fact Sheets are never written as rows, so validation and version history always apply.

## Consequences

- A new table needs a migration, a struct and its name in the list of tables.
- One contract test runs against both stores.
- Complex queries still need their own SQL.
- If the process stops between sending and saving the result, an email can arrive twice. This is accepted, because the alternative is a lost email.
