# ARM Diagrams & Impact Analysis

PanoptiCore automatically extracts and lays out **Schwarz Architecture Runtime Model (ARM)** diagrams directly from your EAM graph — eliminating stale manual drawings.

## Two Flight Levels

In **ARM Diagrams** (`/arm`), choose between:

1. **Operational (`Product` / `Application` Scope):**
   - Renders the root Application, exposed Services, owned DataObjects, realized Capabilities, upstream/downstream Dependencies, and `RUNS_ON` Platforms.
   - Enforces ARM platform rules (platform-internal dependencies are not duplicated on the application diagram).
2. **Scaled (`Domain` Scope):**
   - Renders the Domain container with nested Teams and Applications, distinguishing intra-domain vs. cross-domain dependencies, external Domain badges, and shared Platforms.

## Deterministic Auto-Layout & Pinned Diagrams

- Diagrams are laid out deterministically using **Vue Flow + `elkjs`**.
- **Live Mode:** Always reflects the latest graph state and auto-layouts nodes.
- **Pinned Mode:** Save custom node coordinates as a persisted diagram. When the underlying graph changes, PanoptiCore merges new nodes/edges and displays a **diff notice** so you stay in sync.

## SVG Export

Click **Export SVG** to download a publication-ready vector diagram stamped with:
- Generation timestamp
- PanoptiCore deep-link URL back to the live diagram

## N-Hop Impact Analysis

Open the **Impact** tab on any Fact Sheet (or use the MCP tool `get_impact_analysis`) to compute depth-bounded (`1..5` hops) **upstream consumers** and **downstream dependencies** before planning changes or decommissioning assets.
