# ADR-0002: Canonical EAM + Schwarz ARM Meta-Model & 3-Layer Versioning Schema

- **Status:** Accepted
- **Date:** 2026-12-16

## Context

PanoptiCore must combine the flexibility of Ardoq's typed graph, the structured Fact Sheet portfolio model of SAP LeanIX, and ServiceNow CSDM's design-vs-runtime clarity—while natively implementing the **Schwarz Architecture Runtime Model (ARM)** (`https://principles.schwarz/arm-spec/`) and **Capability-Based Planning** (`https://principles.schwarz/capability-spec/`). Additionally, versioning is required from the start.

## Decision

### 1. Canonical Graph Meta-Model (PostgreSQL 16)
Store all architecture entities as typed nodes (`components`) and directed typed edges (`relations`), governed by configurable `meta_types` and `meta_relation_types` registries seeded with Schwarz ARM + EAM defaults:

- **Seeded Node Types:**
  - `Domain`, `Team`
  - `Capability` (hierarchical via `parent_id`), `BusinessFunction`
  - `Application` (`sourcing`: `MAKE` | `BUY` | `USE`; `kind`: `STANDARD` | `PLATFORM` | `MODULE`)
  - `Service` (`service_type`: `UI` | `API` | `EVENT`; `visibility`: `INTERNAL` | `EXTERNAL`)
  - `DataObject`
  - `MicroComponent` (ARM Micro Architecture deployable unit)
  - `ITComponent` (ARM Component/Tech Architecture: `Runtime`, `Database`, `SaaS`, `SID`)
  - `Diagram` (saved Vue Flow ARM diagram layouts referencing Fact Sheets)
- **Seeded Relation Types:**
  - `OWNS_APP` (`Team -> Application`, enforces 1 Team per Application)
  - `BELONGS_TO_DOMAIN` (`Team -> Domain`)
  - `IMPLEMENTS_SERVICE` (`Application -> Service`)
  - `CONSUMES_SERVICE` (`Application -> Service`) — primary ARM Dependency
  - `DEPENDS_ON_APP` (`Application -> Application`) — simplified ARM Dependency
  - `OWNS_DATA` (`Application -> DataObject`)
  - `EXCHANGES_DATA` (`Service -> DataObject`)
  - `REALIZES_FUNCTION` (`Service -> BusinessFunction` / `Capability`)
  - `PART_OF_CAPABILITY` (`BusinessFunction -> Capability`, `Capability -> Capability`)
  - `RUNS_ON` (`Application -> Application[Platform]` or `ITComponent`)
  - `CONTAINS_COMPONENT` (`Application -> MicroComponent`)

### 2. Three-Layer Versioning Schema (From Day 1)
1. **Entity / Data Versioning:**
   - Every `components` and `relations` row carries a monotonic `version BIGINT` (optimistic locking via HTTP `If-Match`).
   - Append-only `component_versions` and `relation_versions` tables store full `JSONB` snapshots, `changed_by`, `changed_at`, and `change_reason` on every create, update, or soft-delete.
2. **API Versioning:**
   - All REST endpoints are prefixed under `/api/v1/`.
3. **Database Schema Versioning:**
   - Numbered SQL migration files (`0001_init.up.sql` / `.down.sql`).

## Consequences

- Full audit trail, point-in-time diffs, and rollback capability without retrofitting.
- PostgreSQL `JSONB` + `tsvector` GIN indexes + depth-bounded recursive CTEs avoid introducing a separate graph database or search cluster prematurely while scaling comfortably to 10,000 users.
