# Capability Maps & Heatmaps

PanoptiCore supports **Capability-Based Planning** with configurable capability levels (`L1..LX`) and strict `N-1` parent-child hierarchy validation.

```mermaid
flowchart LR
  C1["Capability L1"] --> C2["Capability L2"]
  C2 --> P["Product"]
  P --> A["Application"]
  A --> SC["SoftwareComponent"]
  SC --> MC["MicroComponent"]
```

## Four Visualization Modes

In **Capability Map** (`/capabilities`), use the view switch in the page header (**Boxes**, **Heatmap**, **List**, **Graph**) to change between four perspectives. The search field applies to all views.

![Capability map in nested box view](/images/capability-map-nested.png)

1. **Nested Box Map:** Classic EAM capability grid showing L1 pillars and nested L2/L3 capabilities with rolled-up application counts.
2. **Treemap Heatmap:** Area-weighted view highlighting capability hotspots by selected metric.
3. **Hierarchical List:** Expandable tabular breakdown with inline rollup metrics and quick-edit actions.
4. **Graph:** Interactive diagram from capability levels to products and applications, laid out like the ARM diagrams. Click a node to open its Fact Sheet.

Use the **Breadcrumb bar** to drill down into any capability subtree and return to higher levels.

## Dynamic Heatmap Metrics

Select a **Heatmap Dimension** in the toolbar to color-code capabilities based on rolled-up child applications:
- **Cloud Readiness (`hosting_model`):** Evaluates the application `hosting_model` attribute with automatic fallback to `RUNS_ON` platform relations.
- **Lifecycle Phase:** Highlights `EndOfLife` or `PhaseOut` risk concentrations.
- **Sourcing & Business Criticality:** Standard governance dimensions.
- **Custom Attributes:** Any heatmap-eligible custom attribute configured by your Admin.

![Capability heatmap for cloud readiness](/images/capability-map-heatmap.png)

## Owner Cockpit ("My Capabilities")

Toggle the **My Capabilities** chip to filter the map to capabilities where you are subscribed as `Responsible` or `Accountable`. Combine this with the built-in **Quick Questions** chips:
- *Cloud Readiness*
- *End-of-Life Risk*
- *Sourcing Distribution*
- *Application Redundancy*
