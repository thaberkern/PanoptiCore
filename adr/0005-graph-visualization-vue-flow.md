# ADR-0005: Graph Visualization with Vue Flow, `elkjs`, and Onyx Design Tokens

- **Status:** Accepted
- **Date:** 2026-12-16
- **Amended by:** [ADR-0006](./0006-harbor-vue-components-replace-onyx.md) (item 3: Harbor tokens and components instead of Onyx)

## Context

PanoptiCore requires interactive, Ardoq/LeanIX-style dependency graphs and Schwarz ARM diagrams (both operational Product-level and scaled Domain-level views) that stay synchronized with the underlying PostgreSQL Fact Sheet graph and match the Onyx Design System.

## Decision

1. **Diagram Engine:** Use **Vue Flow** (`@vue-flow/core`, `@vue-flow/controls`, `@vue-flow/minimap`, `@vue-flow/background`) for native Vue 3 reactive custom nodes and edges.
2. **Deterministic Auto-Layout:** Use **`elkjs`** to compute compound/hierarchical layouts (nested Domain -> Team -> Application containers, docked Service ports, and Platform reference boxes) as specified in [spec/0001-arm-diagram-auto-generation.md](../spec/0001-arm-diagram-auto-generation.md).
3. **Onyx Visual Compliance:** Style all custom Vue Flow nodes and edges exclusively with Onyx CSS design tokens (`--onyx-color-*`, `--onyx-radius-*`, `--onyx-font-family`) and Onyx components (`OnyxTag`, `OnyxBadge`, `OnyxIcon`).

## Consequences

- First-class Vue 3 developer experience with full control over custom ARM node shapes.
- Diagrams are always data-driven (live or pinned coordinate overlay) rather than static, stale drawings.
