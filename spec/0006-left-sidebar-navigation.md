# SPEC-0006: Left Sidebar Navigation, Duotone Icons & App Version Badge

- **Status:** Approved
- **Related ADRs:** [ADR-0001](../adr/0001-monorepo-and-scaffolding.md)

---

## 1. Layout & Onyx Integration

- Replace the horizontal top navigation bar with a **left vertical sidebar** using native Onyx components:
  - `<OnyxAppLayout nav-bar-alignment="left">`
  - `<OnyxNavBar v-model:expanded="sidebarExpanded" app-name="PanotpiCore" logo-url="/favicon.svg" orientation="vertical">`
- **Default state:** The left sidebar is **expanded by default (`sidebarExpanded = true`)** on desktop so menu labels, icons, and the version badge are immediately visible without hovering or clicking.
- Responsive behavior: collapsible/vertical sidebar on desktop, automatic mobile drawer on narrow viewports.

---

## 2. Duotone Navigation Icons

Each top-level navigation item displays a crisp, **two-tone (duotone) inline SVG icon** designed with `currentColor` (primary stroke/accent) and a soft translucent secondary fill (`fill="currentColor" fill-opacity="0.2"` or Onyx teal/primary accent) so it adapts cleanly to both **Light** and **Dark** modes:

| Item | Route | Duotone Icon |
| :--- | :--- | :--- |
| Dashboard / Übersicht | `/` | 4-tile Dashboard Grid |
| Inventory / Inventar | `/inventory` | Stacked Fact Sheets / Archive |
| ARM Diagrams / ARM-Diagramme | `/arm-diagrams` | Connected Nodes & Edges Graph |
| Capability Map | `/capabilities` | Hierarchical Capability Matrix |
| Admin / Administration *(Admin role)* | `/admin` | Configuration Sliders / Gear |

---

## 3. Application Version Display

- Inject `__APP_VERSION__` from `frontend/package.json` via Vite `define` (`vite.config.ts`) and TypeScript ambient declaration (`src/env.d.ts`).
- Display the version badge (e.g., `v0.7.0`) directly in the left sidebar (`#contextArea` above `OnyxUserMenu`) as well as on the Dashboard so no hardcoded version strings drift out of sync.
