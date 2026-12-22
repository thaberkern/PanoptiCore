# SPEC-0021: Harbor UI Consistency & Usability

- **Status:** Implemented (v0.16.0)
- **Related ADRs:** [ADR-0001](../adr/0001-monorepo-and-scaffolding.md), [ADR-0005](../adr/0005-graph-visualization-vue-flow.md)
- **Related Specs:** [SPEC-0017](./0017-architecture-decision-records.md), [SPEC-0018](./0018-quality-seal-and-asset-ownership.md), [SPEC-0020](./0020-operator-and-user-documentation.md)

---

## 1. Purpose & Scope

The web UI already used the **Harbor Mint** tokens (`frontend/src/styles/mokka-theme.css`), but every view styled Onyx components and native controls on its own. The result was inconsistent and hard to use:

- 64 px of empty space at the top of every page (Onyx grid padding inside the Harbor main panel).
- Oversized, bold Onyx buttons, tabs and tags next to compact Harbor typography; mixed fonts (Source Sans / Geist).
- Per-component copies of native `select` / `input` styling (`*__select`, `*__input` classes).
- Stacked toolbars, create/edit forms appended below long tables, nested cards.
- Admin tab bar overflowing and cutting off sections; detail tabs hidden in an invisible scroll area.
- Mixed German/English labels (hard-coded English strings in ADR, KPI, ADR-type, quality-seal and shell UI).
- Destructive actions (12 delete buttons) executed without confirmation.
- Broken links (`/components/:id`) and full page reloads (`OnyxLink`) for internal navigation.

This specification defines a shared Harbor UI layer and the interaction patterns every view follows.

---

## 2. Harbor UI Layer (`frontend/src/styles/harbor-ui.css`)

Loaded after `mokka-theme.css` from `main.scss`. It contains:

1. **Token bridge** — maps Onyx status/primary/neutral tokens and fonts to Harbor variables (`--accent*`, `--warn*`, `--neg*`, `--info*`, `--font`, `--font-mono`) for light and dark mode.
2. **Onyx overrides** — buttons (36 px, weight 500, ghost/outline variants), icon buttons, tabs (underline, wrapping instead of hidden scroll), tags as Harbor badges, form elements, flat cards, compact tables, Vue Flow (edges, minimap, controls, background).
3. **Native controls** — one global style for `select`, `textarea` and text-like `input`s inside `.mokka-app` (plus `.pc-input`, `.pc-input--sm`).
4. **`pc-*` primitives** — the only building blocks views should use for layout:

| Primitive | Use |
| --- | --- |
| `pc-page` | Vertical page/section stack |
| `PageHeader.vue` (`pc-page-head`) | Title, count, optional subtitle (fact sheet description only), breadcrumbs, meta badges, right-aligned actions |
| `pc-toolbar`, `pc-search`, `pc-seg`, `pc-chips`/`pc-chip` | Single-row filter bars, segmented view switches, toggle chips |
| `pc-section`, `pc-field`, `pc-field-row`, `pc-check`, `pc-form-actions` | Forms and grouped content |
| `pc-list` | Expandable record lists (ADRs) |
| `pc-modal-backdrop`/`pc-modal` | Create/edit dialogs |
| `pc-alert`, `pc-badge`, `pc-empty`, `pc-hint`, `pc-muted`, `pc-mono` | Feedback and text |
| `pc-settings`/`pc-subnav` | Settings layout with grouped left navigation |
| `pc-row-actions`, `pc-icon-btn` | Icon-only row actions |

---

## 3. Interaction Patterns

1. **Page header first.** Every view starts with `PageHeader`; primary actions sit top-right, view switches are `pc-seg` controls in the header.
2. **One toolbar row.** Search (live, debounced; no separate search button), type/metric selects and the advanced filter toggle share one `pc-toolbar`; active filter conditions appear as removable chips.
3. **Dialogs for create/edit.** Create and edit forms open in a `pc-modal` (Escape and backdrop click close it, first field is focused via `v-modal-escape` / `useModal`). Forms are no longer appended below tables.
4. **Icon row actions.** Edit/delete/move in tables are `OnyxIconButton`s with accessible labels.
5. **Confirm destructive actions.** All delete actions go through `confirmDelete()` (`composables/confirmDelete.ts`), rendered once by `ConfirmDialog.vue` in `App.vue`.
6. **Router links.** Internal navigation uses `RouterLink` (`/inventory/:id`), never `OnyxLink`/`href`.
7. **Admin as settings.** `AdminView` uses `pc-settings` with sub-navigation groups *Metamodel*, *Governance*, *Data*; the active section is reflected in `?section=` for deep links.
8. **Full i18n.** All user-facing strings live in `src/i18n/index.ts` (EN + DE), including error fallbacks.
9. **Shared ADR form.** `AdrForm.vue` is used by the ADR directory and the fact-sheet ADR tab (same fields, incl. decision date and tags).
10. **No silent data loss.** Pages with an edit form use `useUnsavedChanges()`; leaving with unsaved input asks first. The save bar stays in view.
11. **Filters apply on demand.** The rule builder edits a draft; URL, chips and counter only show applied conditions.
12. **Actions stay visible.** `pc-form-actions` stick to the bottom of a `pc-modal`; create buttons sit in the heading row. `confirmDelete()` always receives the name of the entry.
13. **Readable values.** Enum values are shown via `lifecycle.*`, `roles.*`, `fieldTypes.*`; dates via `formatDate()`.

---

## 4. Shared Utilities

- `utils/lifecycle.ts` — `LIFECYCLE_PHASES`, `lifecycleColor()`.
- `utils/format.ts` — `formatDate()`; `utils/scroll.ts` — `centerInRow()`.
- `components/DiagramCanvas.vue` — canvas for ARM diagrams and capability graph.
- `utils/adr.ts` — `ADR_STATUSES`, `adrStatusColor()`.
- `composables/useConfirm.ts`, `composables/confirmDelete.ts`, `composables/useModal.ts`, `composables/vModalEscape.ts`, `composables/useUnsavedChanges.ts`.

---

## 5. Acceptance Criteria

- `npm run typecheck` (now `vue-tsc -p tsconfig.app.json`, previously a no-op) passes without errors.
- `npm test` and `npm run build` pass.
- Dashboard, Inventory, Fact Sheet (all tabs), ADRs, Capability Map, ARM Diagrams and all Admin sections render consistently in light and dark mode.
- No remaining per-component native control styles (`*__select`, `*__input`) and no `OnyxLink` for internal routes.
