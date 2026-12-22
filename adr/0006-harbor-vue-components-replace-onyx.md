# ADR-0006: Own Harbor Vue Components Replace the Onyx Design System

- **Status:** Accepted
- **Date:** 2026-12-22
- **Amends:** [ADR-0001](./0001-monorepo-and-scaffolding.md) (`sit-onyx` as UI library), [ADR-0005](./0005-graph-visualization-vue-flow.md) (item 3, "Onyx Visual Compliance")

## Context

ADR-0001 selected `sit-onyx` as the UI library. Since then the UI has moved to the **Harbor Mint** look shared with the sibling products Mokka Barista and StockHarbor. Onyx now provides the component markup, while its appearance is overridden:

- `mokka-theme.css` and `harbor-ui.css` contain about 85 lines with `.onyx-*` selectors, plus a mapping from Harbor tokens to `--onyx-*` tokens. These depend on Onyx internals and can break on any Onyx update.
- Only 10 Onyx components are in use: `OnyxButton` (68 usages), `OnyxTag` (39), `OnyxIconButton` (23), `OnyxTable` (18), `OnyxInput` (11), `OnyxTab` / `OnyxTabs` (8), `OnyxPageLayout` (7), `OnyxCard` (2) and `OnyxHeadline` (2), plus 5 icons from `@sit-onyx/icons`.
- Selects, checkboxes, dialogs, toolbars, segmented controls and lists are already native elements or own `pc-*` primitives (SPEC-0021).
- In the v0.16.0 production build, Onyx accounts for about 375 KB of CSS and 195 KB of JavaScript (minified, uncompressed).

StockHarbor has a small, proven set of UI primitives (`Button`, `Field`, `Card`, `PageHeader`, `EmptyState`, `Skeleton`, `SegmentedControl`). It is built with React, Next.js and Tailwind CSS, so its components cannot be used in this Vue application.

## Options Considered

1. **Keep Onyx with Harbor overrides.** No migration effort and Onyx keeps providing accessibility behavior. The override layer, the bundle size and the dependency on Onyx internals remain.
2. **Own Vue components modeled on StockHarbor (chosen).** Small component set, no override layer. Accessibility and maintenance become our responsibility.
3. **Embed the StockHarbor React components.** Rejected: requires a second UI framework and Tailwind CSS in the same application.
4. **Adopt another Vue library.** Rejected: needs the same kind of theming layer for a component set this small.

## Decision

1. **Own components:** Build a small set of Vue 3 components in `frontend/src/components/ui/`: `HButton`, `HIconButton`, `HTag`, `HTable`, `HField` / `HInput`, `HTabs` / `HTab`, `HCard` and `HIcon`. Existing own components such as `PageHeader` are kept.
2. **StockHarbor is the visual reference:** Shapes, spacing, variants and states follow StockHarbor's `src/components/ui.tsx`. The code is rewritten for Vue; there is no shared package.
3. **Plain CSS on Harbor tokens:** Components use the existing Harbor CSS variables and `pc-*` primitives. Tailwind CSS is not introduced, and `--onyx-*` tokens are replaced everywhere, including Vue Flow nodes and edges and the ARM layout code (`frontend/src/arm/layout.ts`).
4. **Icons:** The few icons needed are kept as local SVGs next to the existing duotone icons, without a new icon dependency.
5. **Accessibility is part of the component contract:** Native elements first, visible focus, labels linked to fields with error text, accessible names for icon buttons, and the WAI-ARIA tabs pattern with arrow-key navigation. Keyboard and ARIA behavior is covered by unit tests.
6. **Incremental migration:** Onyx and Harbor components coexist while views are migrated one by one. `sit-onyx` and `@sit-onyx/icons` are removed only when no import, `.onyx-*` selector or `--onyx-*` token is left.

The Vue Flow and `elkjs` decisions in ADR-0005 are unchanged, as are the other parts of ADR-0001.

## Consequences

**Positive**

- One styling system with the same look as the sibling products, and no overrides of third-party internals.
- Two fewer runtime dependencies and a considerably smaller frontend bundle.

**Negative**

- PanoptiCore no longer follows the Onyx part of the Schwarz Web Frontend Principles referenced in ADR-0001. If compliance becomes mandatory, this decision has to be revisited.
- Accessibility, browser compatibility and maintenance of the components are our responsibility.
- Harbor components exist separately in StockHarbor (React) and PanoptiCore (Vue), so visual changes must be carried over by hand.
- During the migration both libraries are shipped, so the bundle temporarily grows.

**Follow-up**

- [SPEC-0022](../spec/0022-harbor-vue-component-library.md) defines component APIs, migration order and acceptance criteria.
- Completed in v0.17.0: all views are migrated, Onyx is removed and `AGENTS.md` describes the new component rules.
