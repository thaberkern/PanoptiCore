# SPEC-0024: Teams, Employees & Organization Chart

- **Status:** Implemented (v0.20.0)
- **Related ADRs:** [ADR-0007](../adr/0007-employees-outside-the-fact-sheet-model.md), [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0005](../adr/0005-graph-visualization-vue-flow.md)
- **Related Specs:** [SPEC-0009](./0009-generic-public-rest-api.md), [SPEC-0014](./0014-admin-csv-import-wizard.md), [SPEC-0018](./0018-quality-seal-and-asset-ownership.md), [SPEC-0021](./0021-harbor-ui-consistency.md), [SPEC-0023](./0023-local-user-management.md)

---

## 1. Purpose & Scope

PanoptiCore knows teams as Fact Sheets, but not who works in them. This spec adds employees, assigns them to teams and shows two organization charts: the **line organization** (who reports to whom) and the **product organization** (who is responsible for which domain, product and application).

**In scope:** employees with tags and location, team membership and team lead, reporting line with freely named roles, one team per product, both charts with filters, CSV import and an API for regular synchronization.

**Out of scope:** capacity or percentage per team, vacancies and planned positions, HR data such as salary, contract or absence, photos, history of organizational changes, LDAP or SCIM connectors, MCP tools for employee data.

### 1.1 Decisions

| Topic | Decision |
| :--- | :--- |
| Asset owners | Remain system users. A user and an employee with the same email are the same person |
| Line organization | People report to people, with any number of levels |
| Teams in the line organization | A team has a lead. Members report to the lead of their home team unless another supervisor is set |
| Team membership | Several teams per employee, one of them is the home team |
| Product and team | At most one team per product, a team can have several products |
| Product organization | Domain → Product with its Applications → Team → Employees. Capabilities can replace domains as the top level |
| Access | All signed-in users see the data. Contributors create and edit employees, admins maintain tags, locations and role names |
| Data entry | Form, CSV import and a bulk API |

### 1.2 Current State

1. `Team` is a Fact Sheet type. `OWNS_APP` connects teams with applications, `BELONGS_TO_DOMAIN` connects teams and applications with domains. Teams therefore stay Fact Sheets and are not modeled twice.
2. Every Fact Sheet has the field `owner_team_id`. The API accepts it and KPIs use it, but the UI does not show it.
3. A product cannot be connected with a domain.
4. `owner_user_id` refers to a system user (SPEC-0018).

---

## 2. Terms

| Term | Meaning |
| :--- | :--- |
| **Employee** | Person in the organization, with or without a PanoptiCore login |
| **User** | Login account with a system role (SPEC-0023) |
| **Organization role** | Freely named role in the line organization, such as *Head of Department*. It grants no permissions |
| **Home team** | The team in which an employee appears in the line organization |
| **Team lead** | Employee who leads a team and is the default supervisor of its home members |

---

## 3. Functional Requirements

### 3.1 Employees

- **Fields:** name (required), email (required, unique regardless of case), location (optional), any number of tags, organization role (optional), teams with one home team, supervisor (optional), external ID (optional, unique, for synchronization).
- The first team assigned becomes the home team. If it is removed, the user selects another one in the same dialog.
- Name and link to the user account appear if a user with the same email exists. PanoptiCore never creates user accounts for employees.
- Deleting removes the personal data permanently. People who reported to the deleted person fall back to the lead of their home team, and the confirmation states how many are affected. If the person led a team, the team has no lead.
- Employees are not versioned like Fact Sheets, because an immutable history would prevent the deletion of personal data. Changes are logged with actor, employee ID and action, without name or email.

### 3.2 Tags, Locations & Organization Roles

- **Tag:** unique name, for example `SoftwareEngineer`.
- **Location:** unique name, country (ISO 3166-1 alpha-2) and optional city. The country of an employee always comes from the location.
- **Organization role:** unique name and sort order. The level in the chart results from the reporting line, not from the role.
- Names are unique regardless of case and surrounding spaces. Renaming applies everywhere. Entries in use cannot be deleted, the message states the number of employees.

### 3.3 Teams

- The Fact Sheet of a `Team` gets a tab *Members* with the lead, home members and further members. Employees can be added and removed there.
- The lead is an employee and may lead several teams.
- Members, lead and products of a team are not part of the Fact Sheet version history.
- If a team Fact Sheet is deleted, its memberships end. Home members without another supervisor appear under *Without supervisor*.

### 3.4 Reporting Line

The effective supervisor is determined in this order:

1. the supervisor set for the employee
2. the lead of the home team, unless this is the employee
3. none

- Employees without a supervisor who have reports are top-level nodes. All others without a supervisor are collected in the group *Without supervisor*, so gaps stay visible.
- A change that would create a circle is rejected and names the people involved. This applies to changes of supervisor, home team and team lead. Check and change run in one transaction with a shared lock.

### 3.5 Products

- The Fact Sheet of a `Product` gets the field *Responsible team*. It uses `owner_team_id`, so existing KPIs work without changes. The value must be a `Team` Fact Sheet.
- `BELONGS_TO_DOMAIN` also allows `Product` as source.
- The inventory can filter by responsible team and show it as a column.

---

## 4. Organization Charts

Page **Organization** (`/organization`) in the sidebar group *Workspace*. The URL holds view and filters.

### 4.1 Line Organization

- Each node is a person with name, organization role, home team, location and tags. Leads show the teams they lead.
- Collapsed branches show the number of people below them.

### 4.2 Product Organization

| Level | Content | Responsible person shown |
| :--- | :--- | :--- |
| 1 | Domain, or the capability hierarchy L1 to Lx if switched | Owner of the Fact Sheet |
| 2 | Product, with its applications listed in the node | Owner of the product; owner per application |
| 3 | Responsible team | Team lead |
| 4 | Employees of the team, including further members | – |

- **Domain of a product:** `BELONGS_TO_DOMAIN` of the product, otherwise the domain of its team, otherwise the group *Without domain*. With capabilities on top, `SUPPORTS_CAPABILITY` is used, otherwise the group *Without capability*.
- Applications without a product and teams without a product appear in a group of their domain. An application with a different team than its product shows that team.
- Missing owners and missing teams are marked. Inactive owners are shown as inactive (SPEC-0023).
- If an owner has no employee record, the node shows the user's name and a hint. Name and email come from the user account.
- Teams and people can appear more than once, for example if a team has several products. Totals count each person once.

### 4.3 Filters

- Filters for tags, location and country, plus search by name.
- Several values of one filter are alternatives, different filters are combined. Example: `SoftwareEngineer` or `Architect`, and country Germany.
- The chart keeps the path from each match to the top. People on this path who do not match are dimmed, branches without a match are hidden.
- The toolbar shows the number of matching people. Owners without an employee record do not match filters for tag, location or country.
- Filters stay active when switching between the two charts.

### 4.4 Display

- Vue Flow with `DiagramCanvas.vue` and an own compact tree layout (`chartLayout.ts`) that stacks people without reports in columns: zoom, pan, fit to view, expand and collapse per node.
- The first levels are expanded initially, with an active filter the paths to matches. Very large groups stay collapsed.
- Clicking a person opens a panel with details, email link, supervisor, direct reports, teams and owned Fact Sheets. Clicking a Fact Sheet node opens the Fact Sheet.
- SVG export of the visible chart.
- On narrow screens and as an alternative for keyboard and screen readers, the same data is available as an indented tree list.

---

## 5. Data Model

Migration `0016_organization.up.sql`, idempotent:

| Table | Columns |
| :--- | :--- |
| `locations` | `id`, `name`, `city`, `country_code` |
| `employee_tags` | `id`, `name` |
| `org_roles` | `id`, `name`, `sort_order` |
| `employees` | `id`, `name`, `email`, `location_id`, `org_role_id`, `manager_id`, `external_id`, `version`, `created_at`, `updated_at` |
| `employee_tag_assignments` | `employee_id`, `tag_id` |
| `team_members` | `employee_id`, `team_id`, `is_home` |
| `team_leads` | `team_id` (primary key), `employee_id` |

- Unique indexes on `lower(name)` of the three lists. Emails are stored in lower case, `email` and `external_id` have deferrable unique constraints, so a synchronization can swap values.
- A partial unique index allows one row with `is_home` per employee.
- `manager_id` and `team_leads.employee_id` are cleared or removed when the employee is deleted.
- The link to a user is a comparison of `lower(email)`, no additional column.
- The migration adds `Product` to the source types of `BELONGS_TO_DOMAIN` in existing databases. `DefaultMetaModel` is changed in the same way.
- `PostgresStore` and `MemoryStore` get the same methods. The demo data gets a few fictitious employees.

---

## 6. API

| Endpoint | Role | Purpose |
| :--- | :--- | :--- |
| `GET /api/v1/employees?q=&tag=&location=&country=&team=` | Viewer+ | List with paging |
| `GET /api/v1/employees/{id}` | Viewer+ | Details with effective supervisor, reports, teams, owned Fact Sheets |
| `POST /api/v1/employees`, `PATCH /api/v1/employees/{id}` | Contributor+ | Create and edit; `If-Match` prevents overwriting |
| `DELETE /api/v1/employees/{id}` | Architect+ | Delete permanently |
| `POST /api/v1/employees/bulk` | Contributor+ | Create and update many employees |
| `POST /api/v1/employees/import/csv` | Contributor+ | Same as bulk, as JSON with `content`, `mapping`, `dry_run` and `remove_missing`; the report also contains `headers` and `mapping` |
| `GET /api/v1/teams/{id}/members`, `PUT /api/v1/teams/{id}/members` | Viewer+ / Contributor+ | Lead and members; `revision` prevents overwriting (`VERSION_CONFLICT`) |
| `GET /api/v1/organization/teams` | Viewer+ | Teams with lead, number of members, products and domains |
| `GET /api/v1/organization/chart?view=line\|product&top=domain\|capability&tag=&location=&country=&q=` | Viewer+ | Nodes with `parent_id`, `matches` and `people_below`, and the number of people |
| `GET /api/v1/organization/{tags\|locations\|roles}` | Viewer+ | Lists for selection |
| `POST`, `PATCH`, `DELETE /api/v1/admin/organization/{tags\|locations\|roles}` | Admin | Maintain the lists |

Problem codes: `EMAIL_TAKEN` (existing), `NAME_TAKEN`, `IN_USE`, `REPORTING_CYCLE` (409 each), `VALIDATION_ERROR` (400).

### 6.1 Synchronization

- An entry is matched by `external_id` first, then by email. This way a changed email does not create a second person.
- Supervisor and teams are given by email or external ID and by team name or ID. Entries may refer to people in the same request.
- Fields missing in an entry stay unchanged, an explicit `null` clears them.
- `dry_run=true` returns the planned changes and all errors without saving. A request is saved completely or not at all, with up to 5,000 employees.
- `remove_missing=true` deletes employees with an `external_id` that is not in the request. It requires Architect+ and at least one entry. Employees without `external_id` are never removed.
- Unknown tags, locations, roles and ambiguous team names are errors. They are not created automatically, so typing mistakes do not become new entries.

### 6.2 CSV

- Columns: `email`, `name`, `external_id`, `location`, `role`, `tags`, `home_team`, `teams`, `manager_email`. Several tags or teams are separated by `|`.
- Parsing and delimiter detection come from `internal/csvimport`. Columns are matched by name unless a mapping is given.
- An empty cell clears the value, a missing column leaves it unchanged.
- The dialog always shows the dry run first: new, changed, unchanged and faulty rows.
- The employee list can be exported in the same format. Cells that a spreadsheet would run as a formula are escaped.

---

## 7. UI

- **Organization** has the tabs *Chart*, *Employees* and *Teams* (`?tab=`).
  - *Chart:* switch *Line organization* / *Product organization*, filters, export.
  - *Employees:* table with search and the same filters, create and edit in a dialog, CSV import and export.
  - *Teams:* table with lead, number of members, products and domain. A row opens the Fact Sheet.
- **Admin → Organization:** new tab with the sections *Tags*, *Locations* and *Roles*.
- The product Fact Sheet shows *Responsible team*, the team Fact Sheet the tab *Members*.
- Actions follow `useAuthStore` (`canEdit`, `canDelete`, `isAdmin`). Viewers see no forms or import.
- All texts in DE and EN. Country names come from `Intl.DisplayNames`.

---

## 8. Privacy

- Only the fields in section 3.1 are stored. All signed-in users can see them, which operators must consider before importing employee data.
- Employee data is not available through MCP, so it does not reach language models unintentionally.
- Logs, metrics and error messages contain employee IDs only, except for messages to the person who triggered the request.
- Backups contain deleted employees until they expire. The operator guide mentions this.

---

## 9. Implementation Steps

1. ADR-0007: employees as separate tables instead of Fact Sheets. Migration, domain model, both stores.
2. Reporting line with circle check, team lead and membership.
3. REST endpoints for employees, teams and lists, OpenAPI contract.
4. Bulk API and CSV import and export.
5. Chart endpoint for both views with filters.
6. UI: employees, teams, admin lists, Fact Sheet additions.
7. UI: organization chart with filters, details, tree list and SVG export.
8. User, admin and operator guide, changelog.

---

## 10. Acceptance Criteria

- An employee without a user account can be created, assigned to several teams and appears once in the line organization and in each of their teams in the product organization.
- Changing the lead of a team moves all home members without their own supervisor in the line organization.
- No sequence of changes, also in parallel, creates a circle in the reporting line.
- A role renamed by an admin appears with the new name in the chart.
- The product organization shows the owner of every domain, product and application, and marks missing owners and teams.
- Filtering by tag, location and country shows exactly the matching people and their paths, with the correct number, in both charts.
- Importing the same file twice changes nothing the second time. A faulty row prevents saving and is reported with its row number.
- After deletion, name and email of an employee are no longer in the application tables.
- The chart with 2,000 employees is usable within two seconds after loading the page, with collapsed branches.
- A route table test covers all four roles for the new endpoints.
- `go test ./...`, the PostgreSQL integration tests, `npm run typecheck`, `npm test` and `npm run build` pass.
