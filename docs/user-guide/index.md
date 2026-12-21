# User Guide Overview

Welcome to **PanoptiCore** — an Enterprise Architecture Management (EAM) platform implementing **Capability-Based Planning** and the **Schwarz Architecture Runtime Model (ARM)**.

## Roles & Permissions

PanoptiCore enforces Role-Based Access Control (RBAC) across the Web UI, REST API, and MCP server:

| Role | Capabilities |
| :--- | :--- |
| **Viewer** | Read-only access to Dashboard, Inventory, Capability Maps, ARM Diagrams, ADRs, and SBOMs. |
| **Contributor** | Create and update Fact Sheets, Relations, ADRs, and SBOMs; confirm Quality Seals for owned assets. |
| **Architect** | Full modeling permissions including pinned ARM diagrams, impact analysis, and cross-domain architecture governance. |
| **Admin** | Meta-model administration (`/admin`), Capability Levels, Element Types, Custom Attributes, KPIs, ADR Types, Quality Seal intervals, and CSV imports. |

## Navigation & Workspace

PanoptiCore uses a persistent **left vertical sidebar** (`Harbor Mint` navy rail) for top-level navigation:

![PanoptiCore dashboard with sidebar navigation and EAM KPI scorecard](/images/dashboard-kpi-scorecard.png)

- **Dashboard** — Executive EAM KPI Scorecard with Scorecard and Landscape Heatmap views.
- **Inventory** — Flat list and hierarchical tree across all Fact Sheets with Infinite Scroll and boolean rule filtering.
- **Capability Map** — Interactive L1–LX hierarchy with Nested Box, Treemap Heatmap, List, and Graph views.
- **ARM Diagrams** — Auto-generated Operational (`Product`) and Scaled (`Domain`) architecture diagrams.
- **ADRs** — Global Architecture Decision Record directory (`/adrs`) with full-text search and status filters.
- **Admin** — Meta-model, KPIs, CSV Import Wizard, ADR Types, and Quality Seal settings (Admin role only).

Every page follows the same layout: a page header with the primary actions on the right, a single toolbar row with live search, selects and filters, and compact icon buttons for row actions. Create and edit forms open in dialogs (`Esc` closes them), and every delete asks for confirmation.

### Personal Preferences
In the bottom sidebar controls you can switch:
- **Theme:** Light, Dark, or Auto (system preference).
- **Language:** English (`EN`) or German (`DE`).

> [!TIP]
> Looking to contribute UI screenshots to this documentation? See [UI Screenshot Guidelines](/contributing/screenshots).
