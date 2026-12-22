# Teams, Employees & Organization Chart

The page **Organization** shows who works in which team and who is responsible for which domain, product and application. Employees do not need a PanoptiCore login.

All signed-in users see the page. Contributors create, edit and import employees, Architects also delete them. Admins maintain [tags, locations and roles](/admin-guide/#organization).

## Organization Chart

![Line organization chart](/images/organization-line.png)

Switch between two views:

- **Line organization** — who reports to whom, with any number of levels.
- **Product organization** — domain, product with its applications, responsible team and its members. Choose *By capability* to start with the capability hierarchy instead of domains.

![Product organization chart](/images/organization-product.png)

- **Expand and collapse:** Use the button in a node. It also shows how many people are below it.
- **Details:** Select a person to see contact, supervisor, direct reports, teams and Fact Sheets they are responsible for. Select a domain, product, team or application to open its Fact Sheet.
- **Gaps:** Missing owners, team leads and responsible teams are marked. People without a supervisor and applications without a product or domain have their own groups.
- **List:** Shows the same data as an indented list, which is the default on small screens.
- **Export SVG:** Saves the visible chart.

### Filters

Filter by name, tag, location and country. Several values of one filter are alternatives, different filters are combined: *SoftwareEngineer or Architect*, and *Germany*. The chart keeps the path to each match and dims people on it who do not match. Filters stay active when you switch the view, and they are part of the URL, so you can share a link.

## Reporting Line

The supervisor of a person is

1. the supervisor set for this person, otherwise
2. the lead of their home team.

If the lead of a team changes, all home members without their own supervisor move along. PanoptiCore rejects changes that would make people report to each other in a circle.

## Employees

The tab **Employees** lists everybody with the same filters.

- **Teams:** A person can belong to several teams. One of them is the home team, which determines the line organization.
- **User account:** If a user has the same email address, both are treated as the same person. This connects owners of Fact Sheets with the organization.
- **Delete:** Removes the personal data permanently. People who reported to the deleted person then report to the lead of their home team.

### CSV Import & Export

**Export CSV** saves the filtered list. **Import CSV** reads the same format:

| Column | Content |
| :--- | :--- |
| `email` | Email address, identifies the person if there is no `external_id` |
| `name` | Full name, required for new people |
| `external_id` | Optional ID from another system, for example the staff number |
| `location`, `role` | Names as maintained by an admin |
| `tags`, `teams` | Several values separated by `\|` |
| `home_team` | Home team |
| `manager_email` | Supervisor, if it is not the lead of the home team |

After you choose a file, the dialog shows what would be created, changed or deleted, and all errors with their line. Nothing is saved before you confirm, and a file with errors is not imported at all. Columns with other names can be assigned in the dialog. An empty cell clears the value, a missing column leaves it unchanged.

Architects can also delete employees that are missing in the file. This only affects people with an external ID.

## Teams & Products

- Teams are Fact Sheets. The tab **Members** of a team Fact Sheet contains the lead and the members.
- The Fact Sheet of a product has the field **Responsible team**. The inventory can show it as a column and filter by it.
- The domain of a product is its relation to a domain, otherwise the domain of its team.
