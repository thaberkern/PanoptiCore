# SPEC-0022: Harbor Vue Component Library & Onyx Removal

- **Status:** Implemented (v0.17.0)
- **Related ADRs:** [ADR-0006](../adr/0006-harbor-vue-components-replace-onyx.md), [ADR-0005](../adr/0005-graph-visualization-vue-flow.md)
- **Related Specs:** [SPEC-0021](./0021-harbor-ui-consistency.md)

---

## 1. Purpose & Scope

Replace `sit-onyx` and `@sit-onyx/icons` with own Vue components in the Harbor Mint style. StockHarbor (`src/components/ui.tsx`) is the visual reference; the interaction patterns of SPEC-0021 stay as they are.

**In scope:** component library, migration of all views, token and icon replacement, removal of the Onyx packages, tests, documentation.

**Out of scope:** new features, changed page layouts, backend changes, a package shared with StockHarbor, Tailwind CSS.

---

## 2. Components (`frontend/src/components/ui/`)

The APIs cover only what the application uses today. Attributes and listeners not listed fall through to the native element.

| Component | Replaces | Props | Slots / Events |
| :--- | :--- | :--- | :--- |
| `HButton` | `OnyxButton` | `label`, `variant` (`primary` \| `secondary` \| `ghost` \| `danger`), `size` (`md` \| `sm`), `type` (default `button`), `loading`, `disabled` | default slot (overrides `label`) |
| `HIconButton` | `OnyxIconButton` | `icon`, `label` (required, used as accessible name and tooltip), `tone` (`neutral` \| `danger`), `disabled` | – |
| `HTag` | `OnyxTag` | `label`, `color` (`neutral` \| `info` \| `success` \| `warning` \| `danger`) | – |
| `HTable` | `OnyxTable` | `striped`, `isEmpty` (shows the `empty` slot) | `head`, default (rows), `empty`, `footer` |
| `HField` | label, hint and error part of `OnyxInput` | `label`, `required`, `hint`, `error` | default slot, receives `id`, `describedby`, `invalid` |
| `HInput` | `OnyxInput` | `modelValue`, `label`, `type`, `required`, `hint`, `error` | `update:modelValue` |
| `HTabs`, `HTab` | `OnyxTabs`, `OnyxTab` | `HTabs`: `modelValue`, `label`; `HTab`: `value`, `label` | `update:modelValue`; `HTab` default slot is the panel |
| `HCard` | `OnyxCard` | – | default slot |
| `HIcon` | `OnyxIcon` | `icon`, `size` | – |

Without a dedicated replacement:

- `OnyxPageLayout` → the existing `pc-page` container
- `OnyxHeadline` → native `h2` / `h3`

**Mapping of existing usages**

| Onyx | Harbor |
| :--- | :--- |
| `OnyxButton` without `mode` | `variant="primary"` |
| `mode="outline"` | `variant="secondary"` |
| `mode="plain"` | `variant="ghost"` |
| `color="danger"` | `variant="danger"` |
| class `pc-btn-sm` | `size="sm"` |
| `OnyxTable` slots `bottomLeft`, `pagination` (Inventory) | slot `footer` |

### 2.1 Behavior

1. **Types:** Status colors use one exported type, which replaces the Onyx-compatible `StatusColor` in `utils/lifecycle.ts`. `ColorSchemeValue` (`light` \| `dark` \| `auto`) moves to `stores/preferences.ts`.
2. **Button type:** `HButton` renders `type="button"` by default, so it never submits a form by accident. Submit buttons set `type="submit"` explicitly.
3. **Loading:** While `loading`, the button is disabled, keeps its width and sets `aria-busy="true"`.
4. **Number inputs:** `HInput` always emits strings, also for `type="number"`. This avoids the `.trim()` errors fixed in v0.16.0.
5. **Validation:** Native HTML validation is kept; `error` sets `aria-invalid` and links the message through `aria-describedby`.
6. **Tables:** `HTable` renders a native `table` in a horizontally scrolling wrapper. Sorting, row links and drag & drop remain in the views.

### 2.2 Accessibility

- Visible focus through `--focus-ring` on every interactive element.
- `HTabs` follows the WAI-ARIA tabs pattern: roles `tablist` / `tab` / `tabpanel`, roving `tabindex`, arrow keys, `Home` and `End`. Tabs wrap onto a second line instead of being cut off.
- Text and status colors meet WCAG 2.1 AA contrast in light and dark mode. Mint (`--accent`) is never used as a text color on light surfaces.
- Animations respect `prefers-reduced-motion`.

---

## 3. Styles, Tokens & Icons

1. Component styles live with the component as scoped CSS and use only Harbor variables from `mokka-theme.css`. Layout primitives (`pc-*`) stay in `harbor-ui.css`.
2. The status tokens defined in `harbor-ui.css` (`--ok*`, `--info*`) move to `mokka-theme.css`. The Onyx token bridge and all `.onyx-*` overrides are deleted at the end.
3. Token replacement in views, `KpiScorecard.vue` and `arm/layout.ts`:

| Onyx token | Harbor token |
| :--- | :--- |
| `text-icons-neutral-intense` / `-medium` | `--foreground` / `--muted` |
| `base-background-blank` / `-tinted` | `--surface` / `--surface-2` |
| `component-border-neutral` | `--border` |
| `base-primary-500` / `-100` | `--accent-strong` / `--accent-soft` |
| `base-success-500` / `-100` | `--ok` / `--ok-soft` |
| `base-warning-500` / `-100` | `--warn` / `--warn-soft` |
| `base-danger-500` / `-100` | `--neg` / `--neg-soft` |
| `base-info-500` / `-100` | `--info` / `--info-soft` |
| `text-icons-*-intense` (status and primary text) | `--accent-text`, `--warn-text`, `--neg-text`, `--info-text` |
| `radius-*`, `spacing-*` | literal values as used by the `pc-*` primitives |

4. The five Onyx icons in use (edit, trash, arrow up, arrow down, target) become local arrays of SVG path strings (rendered by `HIcon` without `v-html`) in `frontend/src/assets/icons.ts`.
5. `sit-onyx/global.css` also provides base styles. What the application relies on (box sizing, margins, base typography) moves to `mokka-theme.css`, so removing it causes no visual regressions.

---

## 4. Migration Order

Onyx and Harbor components coexist until step 5. Each step leaves the application buildable and usable.

1. **Library:** Components, types, icons and unit tests. Adds the dev dependencies `@vue/test-utils` and `happy-dom`, because component tests need a DOM.
2. **Shared and small components:** `ConfirmDialog`, `AdrForm`, `DynamicAttributesForm`, `InventoryColumnsEditor`, `AdvancedFilterBar`, `AssetAdrsPanel`, `ComponentBomManager`, `EntityRelationsManager`.
3. **Views:** `DashboardView` with `KpiScorecard`, `AdrListView`, `CapabilityMapView`, `ArmDiagramView` with `arm/layout.ts`, `InventoryView`, `ComponentDetailView`.
4. **Administration:** `AdminView`, `AdminKpisManager`, `AdminAdrTypesManager`, `AdminQualitySealManager`, `AdminCsvImportWizard`.
5. **Removal:** `createOnyx`, Onyx style and locale imports in `main.ts`, token bridge and overrides, `vendor-onyx` chunk in `vite.config.ts`, both packages in `package.json`.
6. **Documentation:** Update the component rules in `AGENTS.md`, `ARCHITECTURE.MD`, and retake the screenshots in `docs/public/images/`.

---

## 5. Acceptance Criteria

1. `grep -rniE "onyx" frontend/src frontend/package.json frontend/vite.config.ts` returns no matches.
2. `npm run typecheck`, `npm test` and `npm run build` pass.
3. Unit tests cover button type and loading state, accessible name of icon buttons, label and error linking of inputs, string values of number inputs, and keyboard navigation of tabs.
4. All views and dialogs are checked in light and dark mode, in DE and EN, and at a narrow window width.
5. All forms, dialogs, tabs and row actions can be operated by keyboard alone.
6. ARM diagrams and the exported SVG show the correct colors in both modes.
7. The combined size of the built JavaScript and CSS is at least 400 KB (minified, uncompressed) smaller than in v0.16.0, where the Onyx chunks accounted for about 570 KB.
