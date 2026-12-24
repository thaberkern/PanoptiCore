---
layout: home

hero:
  name: "PanoptiCore"
  text: "Enterprise Architecture & Schwarz ARM"
  tagline: "Unified EAM inventory, Capability Maps, auto-generated ARM diagrams, ADRs, SBOMs, Quality Seals, and native MCP support — in Harbor Mint."
  image:
    src: /favicon.svg
    alt: PanoptiCore Logo
  actions:
    - theme: brand
      text: User Guide
      link: /user-guide/
    - theme: alt
      text: Operator Guide
      link: /operator-guide/
    - theme: alt
      text: REST API & MCP
      link: /integrations/rest-api

features:
  - title: Inventory, Tree & Advanced Filters
    details: Browse >30,000 architecture artifacts in a flat list or lazy-loaded hierarchy tree, build boolean AND/OR rules, save presets, and share filter URLs.
    link: /user-guide/inventory-and-filters
  - title: Capability Maps & ARM Diagrams
    details: Configure L1–LX capability hierarchies with heatmaps and auto-generate Schwarz ARM diagrams for Products and Domains with elkjs layout and SVG export.
    link: /user-guide/capability-maps
  - title: "Governance: ADRs, SBOM & Quality Seal"
    details: Track Architecture Decision Records with hierarchy rollup, import CycloneDX/SPDX SBOMs, and enforce periodic owner Quality Seal confirmations.
    link: /user-guide/quality-seal-and-ownership
  - title: Roadmap & Scenarios
    details: Plan introductions, replacements and retirements in initiatives, view the landscape at a future date, and compare scenarios before you decide.
    link: /user-guide/roadmap-and-scenarios
  - title: Technology Risk, Tasks & Surveys
    details: Find applications on technology without vendor support, and keep Fact Sheets current with surveys and one task list per person.
    link: /user-guide/technology-risk
  - title: Multi-Target Operations
    details: Deploy and scale PanoptiCore on Docker Compose, Kubernetes (with PgBouncer, Redis & HPA), or Cloud Foundry.
    link: /operator-guide/
  - title: Administration & CSV Import
    details: Configure Element Types, Attribute Sets, Custom Attributes, declarative EAM KPIs, and import landscapes via the 4-phase CSV Wizard.
    link: /admin-guide/
  - title: OpenAPI 3.1 & Native MCP Server
    details: Integrate CI/CD pipelines via Personal Access Tokens or connect AI agents (OpenCode, Claude Code) directly to /mcp.
    link: /integrations/mcp
---
