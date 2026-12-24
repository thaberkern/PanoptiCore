# ADR-0008: External Data Sources Are Optional and Only the Backend Reads Them

- **Status:** Accepted
- **Date:** 2026-12-24
- **Related:** [SPEC-0026](../spec/0026-technology-risk.md), [ADR-0002](./0002-eam-arm-metamodel-and-versioning.md)

## Context

SPEC-0026 needs support dates and, optionally, known vulnerabilities. Until now PanoptiCore opened no outbound connection except to the SMTP server. Many installations run in closed networks, and a list of used software is sensitive information.

## Options Considered

1. **Maintain all dates by hand.** No connection, but too much work and soon outdated.
2. **Ship the catalog with each release.** Works offline, but the data is only as recent as the installed version.
3. **Optional download with file upload as an alternative (chosen).**

## Decision

1. Support dates come from [endoflife.date](https://endoflife.date) (MIT license), vulnerabilities from [OSV](https://osv.dev) (mostly CC-BY 4.0, depending on the original database). The UI names both sources.
2. Both sources are off by default. An Admin switches them on separately. With both off, PanoptiCore opens no connection to them.
3. The catalog is downloaded as a whole, so the source learns nothing about the inventory. OSV receives package names and versions. The admin page says so before activation.
4. Only the backend connects, over HTTPS to fixed hosts, with timeout and size limit and without redirects to other hosts. `HTTPS_PROXY` is supported.
5. The format is read and checked in one place (`internal/tech`). A catalog that is faulty or much smaller than the current one does not replace it without confirmation. Texts are treated as untrusted.
6. Own entries take precedence over the catalog and work without any connection.

## Consequences

- Installations without internet access use the same function with an uploaded file.
- A change of the external format stops updates, not the evaluation. The admin page shows the error and the age of the data.
- Further sources need the same rules: off by default, fixed host, described data flow.
