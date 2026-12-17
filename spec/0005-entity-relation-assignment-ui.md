# SPEC-0005: Entity Relation Assignment UI (Einfache Relations-Zuordnung an Entitäten)

- **Status:** Approved
- **Related ADRs:** [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0005](../adr/0005-graph-visualization-vue-flow.md)
- **Related Specs:** [ARM Diagram Auto-Generation](./0001-arm-diagram-auto-generation.md), [Hierarchical Capability Maps](./0002-hierarchical-capability-maps.md)

---

## 1. Purpose

Provide a fast, intuitive, and error-proof way to add and remove relations directly on every Fact Sheet detail view (`ComponentDetailView.vue`), without requiring users to reason about technical `source_id`/`target_id` directions or UUIDs.

---

## 2. Bidirectional Smart-Labels (Direction Abstraction)

For any opened Fact Sheet with `currentType = component.type`, the UI derives all valid **outgoing** (`currentType ∈ source_types`) and **incoming** (`currentType ∈ target_types`) relation options from `meta_relation_types`, displaying natural bilingual labels (`de-DE` / `en-US`):

| Relation Type | Outgoing Label (Entity is Source) | Incoming Label (Entity is Target) |
| :--- | :--- | :--- |
| `OWNS_APP` | Owns Application / Verantwortet Applikation | Owned by Team / Verantwortliches Team |
| `BELONGS_TO_DOMAIN` | Belongs to Domain / Gehört zu Domäne | Contains Team / App / Enthält Team / App |
| `SUPPORTS_CAPABILITY` | Supports Capability / Unterstützt Capability | Supported by Product / Unterstützt durch Produkt |
| `CONTAINS_APPLICATION` | Contains Application / Enthält Applikation | Part of Product / Teil von Produkt |
| `IMPLEMENTS_SERVICE` | Implements Service / Implementiert Service | Implemented by Application / Implementiert von Applikation |
| `CONSUMES_SERVICE` | Consumes Service / Konsumiert Service | Consumed by Application / Konsumiert von Applikation |
| `DEPENDS_ON_APP` | Depends on Application / Hängt ab von Applikation | Depended on by Application / Abhängige Applikation |
| `OWNS_DATA` | Owns Data Object / Besitzt Datenobjekt | Owned by Application / Verwaltet von Applikation |
| `EXCHANGES_DATA` | Exchanges Data Object / Tauscht Datenobjekt aus | Exchanged via Service / Ausgetauscht über Service |
| `REALIZES_FUNCTION` | Realizes Capability / Realisiert Capability | Realized by Service / App / Realisiert durch Service / App |
| `PART_OF_CAPABILITY` | Child of Capability / Untergeordnet zu Capability | Has Sub-Capability / Hat Sub-Capability |
| `RUNS_ON` | Runs on Platform / Läuft auf Plattform | Hosts Application / Hostet Applikation |
| `CONTAINS_COMPONENT` | Contains Component / Enthält Komponente | Part of Application / Teil von Applikation |
| `CONTAINS_MICROCOMPONENT` | Contains Micro Component / Enthält Mikrokomponente | Part of Component / Teil von Komponente |

- When saving an **incoming** relation, the UI automatically maps `source_id = selectedTargetId` and `target_id = currentComponentId`.
- In the Relations table, every linked Fact Sheet is displayed with its **clear name** as a clickable `<OnyxLink>`, type badge (`OnyxTag`), direction indicator (`→` / `←`), and a **Remove** button (for `Architect` / `Admin` roles).

---

## 3. Lean Add-Relation Form, Expandable Details & Inline Quick-Create

Inside the **Relations** tab of `ComponentDetailView.vue`:

1. **Lean Default Flow:**
   - **Relation Type Selector:** Filtered strictly to relation types valid for `component.type` (outgoing + incoming smart-labels).
   - **Target Entity Picker:** Live searchable picker filtered strictly to the allowed opposite `meta_types` of the chosen relation, automatically excluding the current Fact Sheet and already-linked duplicates.
   - **Primary Action:** **"Add Relation" / "Beziehung hinzufügen"** button (+ optional short *Change Reason*).
2. **Expandable Advanced Details (Optional):**
   - Collapsible section (*"Validity & Metadata"*) for `valid_from`, `valid_to`, and optional relation metadata (e.g., protocol, SLA, notes).
3. **Inline Quick-Create (`+ Quick Create`):**
   - When the user searches for a target Fact Sheet that does not yet exist, an inline button **`+ Create "<search>" as <TargetType> & Link`** appears.
   - Opens a compact inline form (Name, mandatory `element_type_id` if configured for that target type, Lifecycle Phase), creates the new Fact Sheet via `POST /api/v1/components`, and immediately links it via `POST /api/v1/relations`.

---

## 4. Strict Backend Validation & Duplicate Prevention

Enforced in both `MemoryStore.CreateRelation` and `PostgresStore.CreateRelation`:
1. **Self-Reference Block:** Reject `source_id == target_id` (`400 Bad Request`).
2. **Meta-Model Type Check:** Verify `source.Type ∈ meta_relation_type.SourceTypes` and `target.Type ∈ meta_relation_type.TargetTypes` (`400 Bad Request` on mismatch).
3. **Duplicate Prevention:** Reject creating an active relation if an identical non-deleted `(source_id, target_id, relation_type)` already exists (`409 Conflict` / `ErrVersionConflict` or `ErrValidation`).
4. **Full Versioning:** Every created and deleted relation continues to append an immutable snapshot to `relation_versions`.
