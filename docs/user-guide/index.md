# User Guide Overview

Welcome to **PanoptiCore** — an Enterprise Architecture Management (EAM) platform implementing **Capability-Based Planning** and the **Schwarz Architecture Runtime Model (ARM)**.

## Roles & Permissions

PanoptiCore enforces Role-Based Access Control (RBAC) across the Web UI, REST API, and MCP server:

| Role | Capabilities |
| :--- | :--- |
| **Viewer** | Read-only access to Dashboard, Inventory, Capability Maps, ARM Diagrams, Roadmap, Technologies, Organization, ADRs, and SBOMs; complete own tasks and answer surveys. |
| **Contributor** | Additionally create and edit Fact Sheets, Relations, SBOMs, ADRs, responsibilities, employees, team members, pinned diagrams, tasks, surveys, initiatives and own scenarios; confirm Quality Seals for owned assets. |
| **Architect** | Additionally delete Fact Sheets, Relations, ADRs, diagrams and employees; maintain KPIs and targets; approve scenarios, accept technology risks and see all surveys. |
| **Admin** | Additionally manage [users](/admin-guide/#users-roles), the meta-model, employee tags, locations and roles, ADR Types, Quality Seal intervals, technology sources and CSV imports; delete KPIs; confirm any Quality Seal. |

Each user has one role, and the UI shows only the actions that role allows.

### Signing In & Password

An admin creates your account and gives you a one-time password. At the first login you set your own password with at least 12 characters. To change it later, open the menu behind your initials and choose **Change password**; this ends all your other sessions. If you forgot your password, ask an admin to reset it.

## Navigation & Workspace

PanoptiCore uses a persistent **left vertical sidebar** (`Harbor Mint` navy rail) for top-level navigation:

![PanoptiCore dashboard with sidebar navigation and EAM KPI scorecard](/images/dashboard-kpi-scorecard.png)

- **Dashboard** — Executive EAM KPI Scorecard with Scorecard and Landscape Heatmap views.
- **Tasks** — Your open [tasks](/user-guide/tasks-and-surveys) and surveys.
- **Inventory** — Flat list and hierarchical tree across all Fact Sheets with Infinite Scroll and boolean rule filtering.
- **Capability Map** — Interactive L1–LX hierarchy with Nested Box, Treemap Heatmap, List, and Graph views.
- **ARM Diagrams** — Auto-generated Operational (`Product`) and Scaled (`Domain`) architecture diagrams.
- **Roadmap** — [Timeline, initiatives and scenarios](/user-guide/roadmap-and-scenarios).
- **Technologies** — Versions in use and their [vendor support](/user-guide/technology-risk).
- **Organization** — Employees, teams, and [organization charts](/user-guide/organization) by reporting line or by product.
- **ADRs** — Global Architecture Decision Record directory (`/adrs`) with full-text search and status filters.
- **Admin** — Users, meta-model, KPIs, CSV Import Wizard, ADR Types, and Quality Seal settings (Admins; Architects see KPIs only).

Every page follows the same layout: a page header with the primary actions on the right, a single toolbar row with live search, selects and filters, and compact icon buttons for row actions. Create and edit forms open in dialogs (`Esc` closes them), and every delete asks for confirmation.

### Personal Preferences
In the bottom sidebar controls you can switch:
- **Theme:** Light, Dark, or Auto (system preference).
- **Language:** English (`EN`) or German (`DE`).

> [!TIP]
> Looking to contribute UI screenshots to this documentation? See [UI Screenshot Guidelines](/contributing/screenshots).
