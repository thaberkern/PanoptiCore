# ARM Diagrams & Impact Analysis

PanoptiCore automatically extracts and lays out **Schwarz Architecture Runtime Model (ARM)** diagrams directly from your EAM graph — eliminating stale manual drawings.

## Two Flight Levels

In **ARM Diagrams** (`/arm-diagrams`), use the **Application / Domain** switch in the toolbar and pick the root element. Layer chips show or hide Data Objects, Capabilities and Platforms.

1. **Operational (`Product` / `Application` Scope):**
   - Renders the root Application, exposed Services, owned DataObjects, realized Capabilities, upstream/downstream Dependencies, and `RUNS_ON` Platforms.
   - Enforces ARM platform rules (platform-internal dependencies are not duplicated on the application diagram).

![Operational ARM diagram for an application](/images/arm-diagram-application.png)
2. **Scaled (`Domain` Scope):**
   - Renders the Domain container with nested Teams and Applications, distinguishing intra-domain vs. cross-domain dependencies, external Domain badges, and shared Platforms.

![Scaled ARM diagram for a domain](/images/arm-diagram-domain.png)

## Deterministic Auto-Layout & Pinned Diagrams

- Diagrams are laid out deterministically using **Vue Flow + `elkjs`**.
- **Live Mode:** Always reflects the latest graph state and auto-layouts nodes.
- **Pinned Mode:** Click **Save layout** to store custom node coordinates as a persisted diagram. When the underlying graph changes, PanoptiCore merges new nodes/edges and displays a **diff notice** so you stay in sync.

## SVG Export

Click **Export SVG** to download a publication-ready vector diagram stamped with:
- Generation timestamp
- PanoptiCore deep-link URL back to the live diagram

## N-Hop Impact Analysis

Open the **Impact Analysis** tab on any Fact Sheet (or use the MCP tool `get_impact_analysis`) to compute depth-bounded (`1..5` hops) **upstream consumers** and **downstream dependencies** before planning changes or decommissioning assets.

![Impact analysis tab on a Fact Sheet](/images/fact-sheet-impact.png)
