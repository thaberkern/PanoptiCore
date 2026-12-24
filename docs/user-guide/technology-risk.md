# Technology Risk

PanoptiCore compares the versions in the [SBOM](/user-guide/adrs-and-sbom) with the support dates of the vendors and shows which applications run on technology without support.

## Levels

| Level | Condition |
| :--- | :--- |
| **High** | Security support has ended, or a critical or high vulnerability is known |
| **Medium** | Security support ends within 12 months (configurable), or only paid extended support is left |
| **Low** | Security support continues longer |
| **Unknown** | No product, version or date is known. This never means *no risk* |

An asset takes the highest level of its own entries, its child components and the platforms it runs on. The Fact Sheet names the cause with component, product, version and date.

## Where You Find It

- **Technologies** in the sidebar: overview with coming support ends, all products with versions and usage, and unassigned entries.
- **Fact Sheet:** level in the header and details per entry in the tab *Bill of Materials*. IT components have this tab too, so you can record databases and servers.
- **Inventory:** column and filters *Technology risk*, *Technology* and *Support ends before*.
- **Capability map and KPIs:** metric *Technology risk* and KPI *Technology Risk*.

## Assigning Entries

Entries are matched by Package URL, name and alias. If nothing matches, they appear under *Technologies → Unassigned* with suggestions. An assignment applies to all entries with the same name, vendor and package type, also in future imports. Mark small libraries as *not relevant*.

Architects can add own products and dates, for example for internal platforms or a contract for extended support. Own dates take precedence.

## Accepting a Risk

An Architect can accept a risk for one asset and product, with a reason and for at most 12 months. The level stays visible and is marked as accepted. The acceptance ends on its date or when the version changes.

## Sources

Support dates come from [endoflife.date](https://endoflife.date), vulnerabilities from [OSV](https://osv.dev). An Admin switches the sources on. PanoptiCore shows when it last checked. *No known vulnerabilities* does not mean that a package is free of them.
