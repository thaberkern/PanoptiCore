# UI Screenshot Guidelines

To keep the PanoptiCore documentation consistent with the **Harbor Mint** web interface, follow these conventions when adding or updating screenshots in `docs/public/images/`.

## Directory & Naming

Place all screenshots under `docs/public/images/` using lowercase kebab-case names:

- `docs/public/images/dashboard-kpi-scorecard.png`
- `docs/public/images/inventory-advanced-filters.png`
- `docs/public/images/capability-map-heatmap.png`
- `docs/public/images/arm-diagram-domain.png`
- `docs/public/images/fact-sheet-quality-seal.png`
- `docs/public/images/admin-csv-import-wizard.png`

## Capture Standards

1. **Resolution:** `1440×900` viewport at `2x` device scale factor (crisp Retina/HiDPI PNG).
2. **Theme:** Capture primarily in **Harbor Mint Light** mode; add `-dark.png` variants for dark-mode-specific callouts if needed.
3. **Sample Data:** Use realistic anonymized demo data (never customer-confidential data or real credentials).
4. **Referencing in Markdown:**
   ```markdown
   ![Inventory Advanced Filters](/images/inventory-advanced-filters.png)
   ```
   *(VitePress automatically prepends the configured `base` path `/panopticore/`.)*
