# Aufgaben

## Hierarchische Capability Maps, Custom Attributes & Element-Typen (Specs)

- [x] Migration 0002: capability_levels, Product, SoftwareComponent, attribute_definitions & attribute_assignments @status("Erledigt") #backend #metamodel #capability-map #custom-attributes !high <!-- id: t-cap-01 -->
  Implementiert gemäß spec/0002-hierarchical-capability-maps.md & spec/0003-custom-attributes.md inkl. strikter N-1-Hierarchie und Backend-Validierung.
- [x] Admin-Interface für Capability-Levels & Custom Attributes (/admin) @status("Erledigt") #frontend #admin #capability-map #custom-attributes !high <!-- id: t-cap-02 -->
  CRUD-APIs (/api/v1/admin/capability-levels & /api/v1/admin/attributes) und Onyx-Admin-View mit Zuordnungsmatrix & is_required.
- [x] Dynamischer Attribut-Renderer in Fact-Sheet-Formularen @status("Erledigt") #frontend #onyx #custom-attributes !high <!-- id: t-attr-01 -->
  DynamicAttributesForm in InventoryView & ComponentDetailView eingebunden.
- [x] Dynamische Rollup- & Heatmap-Engine (/api/v1/capabilities/analytics) @status("Erledigt") #backend #analytics #capability-map !high <!-- id: t-cap-03 -->
  Rekursive Aggregation inkl. hosting_model-Auswertung (Application-Attribut + RUNS_ON-Fallback) und beliebiger Custom Attributes.
- [x] Capability Map Ansichten: Hierarchische Liste, Nested Box Map, Treemap Heatmap & Vue Flow Graph @status("Erledigt") #frontend #onyx #vue-flow #capability-map !high <!-- id: t-cap-04 -->
  Alle 4 Ansichten inkl. Breadcrumb-Drilldown und dynamischer Heatmap-Dimension umgesetzt.
- [x] Migration 0003 & Implementierung: Element-Typen (Pflichtfeld) & Attribut-Sets @status("Erledigt") #backend #frontend #metamodel #admin !high <!-- id: t-etype-01 -->
  Frei definierbare Element-Typen je Ebene (Capability, Product, Application, SoftwareComponent, MicroComponent) als Pflichtfeld, wiederverwendbare Attribut-Sets an Basis-/Subtypen, Live-Formularwechsel und Admin-Tabs gemäß spec/0004-element-types-and-attribute-sets.md.
- [x] Fact-Sheet-Subscriptions & Owner-Cockpit ("Meine Capabilities") @status("Erledigt") #backend #frontend #governance #capability-map !medium <!-- id: t-cap-05 -->
  Generische subscriptions-Tabelle (Responsible, Accountable, Observer) für Fact Sheets und Capability-Levels sowie Filter "Meine Capabilities" inkl. Frage-Presets (Cloud-Readiness, EoL-Risiko, Sourcing, Redundanz).
- [x] Einfache Relations-Zuordnung an Entitäten (UI + strikte Backend-Validierung) @status("Erledigt") #backend #frontend #onyx #relations !high <!-- id: t-rel-01 -->
  Umsetzung gemäß spec/0005-entity-relation-assignment-ui.md: bidirektionale Smart-Labels (DE/EN), gefilterter Ziel-Picker, Inline Quick-Create fehlender Ziel-Entitäten, aufklappbare Gültigkeits-/Metadatenfelder, Entfernen-Button sowie strikte Meta-Modell-Typprüfung & Duplikatschutz im Backend.
- [x] Linke Seitenleisten-Navigation mit zweifarbigen Icons & Versionsanzeige @status("Erledigt") #frontend #onyx #ui !medium <!-- id: t-nav-01 -->
  Umsetzung gemäß spec/0006-left-sidebar-navigation.md: OnyxAppLayout navBarAlignment="left", OnyxNavBar orientation="vertical", zweifarbige Duotone-Icons je Menüeintrag und dynamische Versionsanzeige aus package.json.
- [x] Advanced Inventory Filters (AND/OR Rule Builder, Saved Views, URL-Sharing & MCP) @status("Erledigt") #backend #frontend #mcp #filter !high <!-- id: t-flt-01 -->
  Umsetzung gemäß spec/0007-advanced-inventory-filters.md: Migration 0005 (saved_filters), POST /api/v1/components/query + Capability-Analytics-Filterung, MCP-Tool query_components, wiederverwendbare <AdvancedFilterBar> (Chips, Visual Rule Builder, URL-Sync, gespeicherte Filter) in InventoryView & CapabilityMapView.
- [x] Automatischer Login-Redirect & Silent Token Refresh bei abgelaufener Session @status("Erledigt") #frontend #auth !high <!-- id: t-auth-01 -->
  Umsetzung gemäß spec/0008-authentication-and-session-handling.md: Zentraler 401-Interceptor mit Single-Flight Silent Refresh, automatischer Weiterleitung auf /login?reason=session_expired&redirect=..., proaktiver JWT-exp-Prüfung im Router-Guard und Rückkehr zur ursprünglichen Seite nach erneutem Login.
- [x] Inventory Liste & Hierarchie-Baum, serverseitige Sortierung, Paging (>30k) & konfigurierbare Spalten (SPEC-0011) @status("Erledigt") #backend #frontend #onyx #inventory !high <!-- id: t-inv-01 -->
  Umsetzung gemäß spec/0011-inventory-list-tree-and-columns.md: Icon-Umschalter Liste/Tree oben rechts, serverseitige Sortierung nach allen Spalten, Paging & Lazy-Tree-Loading, Migration 0008 (inventory_column_configs) mit Admin-Standard & individueller User-Konfiguration.
- [x] Component Bill of Materials (SBOM), CycloneDX/SPDX Import & Cross-Inventory SemVer-Filter (SPEC-0012) @status("Erledigt") #backend #frontend #mcp #sbom !high <!-- id: t-bom-01 -->
  Umsetzung gemäß spec/0012-component-bill-of-materials.md: Migration 0009 (component_bom_entries), CRUD & CycloneDX/SPDX-Importer (/api/v1/components/{id}/bom), korrelierter BOM-Filter (Name + SemVer-Range + Hersteller) mit Hierarchie-Rollup in Inventory & MCP sowie SBOM-Tab in ComponentDetailView.
- [x] Admin CSV-Import-Wizard (4 Phasen: Upload, Spalten-Mapping, Werte-Mapping, Import — Start mit Capability Map, SPEC-0014) @status("Erledigt") #backend #frontend #admin #import !high <!-- id: t-csv-01 -->
  Umsetzung gemäß spec/0014-admin-csv-import-wizard.md: Migration 0011 (csv_import_templates), CSV-Parser (Auto-Delimiter/BOM), Wide- & Parent-Ref-Hierarchie-Import, Distinct-Value-Mapping, Dry-Run-Validierung, Upsert/Skip-Strategie und 4-Phasen Onyx-Wizard im Admin-Bereich.
- [x] Admin-UI Ergonomie: Verschiebbare Capability-Levels & Icon-Buttons für Aktionen (SPEC-0016) @status("Erledigt") #backend #frontend #admin #onyx !medium <!-- id: t-adm-01 -->
  Umsetzung gemäß spec/0016-admin-ui-ergonomics-and-level-reordering.md: Atomarer Endpunkt PUT /api/v1/admin/capability-levels/reorder (Hoch/Runter + Drag & Drop) sowie einheitliche OnyxIconButton-Aktionen (iconEdit, iconTrash, iconArrowSmallUp/Down) in AdminView, InventoryColumnsEditor und AdminKpisManager.

## Phase 4 — Nativer MCP-Server, Company IdP & 10k-User Scale

- [x] Nativer MCP-Server im Go-Backend (/mcp) @status("Erledigt") #backend #mcp #phase4 !high <!-- id: t-p4-01 -->
  Streamable HTTP / SSE MCP-Endpunkt unter /mcp mit geteiltem Authenticator & RBAC. Resources: eam://metamodel, eam://components/{id}, eam://arm/product/{id}, eam://arm/domain/{id}. Tools: search_components, get_arm_context, generate_arm_diagram, query_capability_heatmap, get_impact_analysis, get_component_history, upsert_component, create_relation.
- [ ] Company IdP Integration (OIDC / SIAM, SPEC-0028) @status("Offen") #backend #frontend #auth #phase4 !high <!-- id: t-p4-02 -->
  Gemäß spec/0028-single-sign-on.md. Teilaufgaben im Abschnitt „Single Sign-On (SPEC-0028)“.
- [x] 10.000-User Hardening & >30k Artefakte Skalierung (SPEC-0013) @status("Erledigt") #backend #frontend #k8s #performance #phase4 !high <!-- id: t-p4-03 -->
  Umsetzung gemäß spec/0013-high-performance-scaling-architecture.md: Migration 0010 (component_hierarchy_closure + pg_trgm/JSONB Indizes), SQL-Pushdown für Advanced/BOM-Filter, Keyset/Cursor-Pagination + Infinite Scroll, Cache-Layer (Memory/Redis), gzip + Prometheus /metrics, Frontend Code-Splitting, Async Bulk Jobs, K8s-Manifeste (HPA/PgBouncer/Redis) & k6-Lasttest-Suite (200 parallele VUs / 35k Artefakte).

## Phase 5 — Qualität, Sicherheit & Testabdeckung (SPEC-0015)

- [x] Security Hardening: Prod-Secret-Checks, MaxBytesReader, Login-Rate-Limit, Security-Header & CSV-Injection-Schutz (SPEC-0015) @status("Erledigt") #backend #frontend #security !high <!-- id: t-qa-01 -->
  Erzwinge starke JWT_SECRET/ADMIN_PASSWORD unter APP_ENV=production, 2MB JSON-Body-Limit (http.MaxBytesReader), striktes Login-Rate-Limiting, CSV-Injection-Schutz (sanitizeCSVCell) und HTTP Security-Header (nosniff, DENY, Referrer-Policy, Permissions-Policy in Go & Nginx).
- [x] Code-Modularisierung & Frontend Bundle-Splitting (SPEC-0015) @status("Erledigt") #backend #frontend #quality !medium <!-- id: t-qa-02 -->
  Route-Level Code-Splitting (lazy dynamic imports in router/index.ts) & Vite manualChunks (vendor-elk, vendor-vue-flow, vendor-onyx, vendor-vue): Entry-Chunk von 2.306 KB auf 57,9 KB (18,0 KB gzip) reduziert.
- [x] Backend-Testabdeckung ausbauen & PostgreSQL Integrationstests (SPEC-0015) @status("Erledigt") #backend #testing !high <!-- id: t-qa-03 -->
  Direkte Unit-Tests für internal/auth (81,5%) und internal/store (64,8%), Ausbau von internal/mcp (50,3%) sowie //go:build integration Test-Suite (RunRepositoryContractSuite) gegen PostgreSQL 16 (Gesamtabdeckung internal/... von 45,1% auf 65,2% gesteigert).
- [x] Frontend Unit-Tests erweitern (SPEC-0015) @status("Erledigt") #frontend #testing !medium <!-- id: t-qa-04 -->
  Vitest-Tests für relationLabels (DE/EN Smart-Labels & Filterung), csvSanitize (CWE-1236 Formula-Injection-Schutz), JWT-Expiry/Auth & Preferences (11/11 Tests in 4 Test-Suites grün).

## Generic Public REST API (v1)

- [x] OpenAPI 3.1 Spezifikation befüllen & ausliefern (backend/api/openapi.v1.yml) @status("Erledigt") #backend #api #openapi !high <!-- id: t-api-01 -->
  Vollständige Contract-First-Spezifikation aller /api/v1-Endpunkte, Schemas & Error-Codes in backend/api/openapi.v1.yml inkl. GET /api/v1/openapi.yaml (und optionalem /api/v1/docs) gemäß spec/0009-generic-public-rest-api.md.
- [x] RFC 9457 Problem Details, X-Request-Id & einheitliche Pagination @status("Erledigt") #backend #api !high <!-- id: t-api-02 -->
  Umstellung von writeError auf application/problem+json (inkl. code, request_id, errors[]), X-Request-Id-Middleware/slog-Tracing sowie einheitliche { items, total, limit, offset }-Pagination + ?sort= auf allen Listen-Endpunkten.
- [x] Personal Access Tokens (PAT / M2M Auth) & Token-Management-API @status("Erledigt") #backend #auth #api !high <!-- id: t-api-03 -->
  Migration api_tokens (SHA-256 token_hash, Präfix pc_pat_..., Scopes/Roles, expires_at, revoked_at), Integration in auth.Authenticator sowie GET/POST/DELETE /api/v1/auth/tokens.
- [x] Partielle Updates (PATCH /components/{id}), Opt-In Expansion (?include=relations) & Bulk Upsert @status("Erledigt") #backend #api !high <!-- id: t-api-04 -->
  JSON Merge Patch (RFC 7396) inkl. Key-Merge auf attributes, kanonische Einzelressource unter GET /components/{id} mit ?include=relations, Idempotency-Key-Support sowie POST /api/v1/components/bulk (atomic/partial).
- [x] Edge-Middleware: Konfigurierbares CORS & Token-Bucket Rate Limiting @status("Erledigt") #backend #security #api !medium <!-- id: t-api-05 -->
  CORS_ALLOWED_ORIGINS-Middleware sowie Rate-Limiter mit X-RateLimit-*-Headern und 429 + Retry-After gemäß spec/0009-generic-public-rest-api.md.

## Data-Driven EAM KPIs & Target Management

- [x] Migration 0007_kpis, KPI-Domänenmodell & Default-Seed-KPIs @status("Erledigt") #backend #kpi #metamodel !high <!-- id: t-kpi-01 -->
  Tabellen kpi_definitions, kpi_targets & kpi_snapshots (Migration 0007), Repository-Implementierung in PostgresStore & MemoryStore sowie 8 Standard-EAM-KPIs (Cloud Readiness, EoL-Risiko, Ownership, Pflichtattribute, Data Freshness, Orphans, Capability Coverage) gemäß spec/0010-data-driven-eam-kpis.md.
- [x] Deklarative KPI-Evaluation-Engine & strukturelle meta:-Filter-Prädikate @status("Erledigt") #backend #kpi #analytics !high <!-- id: t-kpi-02 -->
  Erweiterung von filter_eval.go um meta:has_owner, meta:attributes_complete, meta:has_relation & meta:updated_within_days sowie Berechnungs-Engine für ratio_pct, count, number_agg, Scope-Auflösung (global/capability/domain/team), Ampel-Bewertung, gap_to_target & violating_components.
- [x] Generische KPI REST API (/api/v1/kpis), OpenAPI 3.1 & MCP-Tools @status("Erledigt") #backend #api #mcp #kpi !high <!-- id: t-kpi-03 -->
  Contract-first CRUD + PATCH + Targets + Live-Evaluation (/kpis/evaluate) + Snapshots (/kpis/snapshots) gemäß spec/0009-generic-public-rest-api.md in openapi.v1.yml sowie MCP-Tools evaluate_kpis & get_kpi_trend.
- [x] Onyx KPI Scorecard im Dashboard & 1-Klick-Drilldown ins Inventory @status("Erledigt") #frontend #onyx #kpi !high <!-- id: t-kpi-04 -->
  Dashboard-Scorecard mit Zielwert-Anzeige, Ampel-Badge, Trend-Delta, Scope-Umschalter und direktem Drilldown auf abweichende Komponenten in InventoryView.
- [x] Admin-UI für KPIs & Zielwerte sowie Capability-Map KPI-Overlay @status("Erledigt") #frontend #admin #kpi #capability-map !medium <!-- id: t-kpi-05 -->
  Admin-Tab zum Anlegen/Bearbeiten deklarativer KPIs (mit <AdvancedFilterBar>-Regeln) & Scope-spezifischer Zielwerte sowie optionaler KPI-Ampel-Heatmap in CapabilityMapView.
- [x] KPI Scorecard: Heatmap-Ansicht mit Drilldown & klickbare Status-Pills als Schnellfilter @status("Erledigt") #frontend #onyx #kpi !medium <!-- id: t-kpi-06 -->
  Erweiterung von spec/0010-data-driven-eam-kpis.md & KpiScorecard.vue: Ansichtsumschalter (Rows | Heatmap), vollflächige Ampel-Kachel-Heatmap je Topic mit interaktivem Drilldown-Panel (Violations + Inventory-Link) sowie klickbare Status-Pills (On Target, Warning, Off Target, No Data) als Schnellfilter.
- [x] Systemlandschaft-KPI-Heatmap mit Hierarchie-Drilldown & -Rollup (Capability L1..Lx / Domain -> Product -> Application -> ...) @status("Erledigt") #backend #frontend #api #kpi !high <!-- id: t-kpi-07 -->
  Erweiterung von spec/0010-data-driven-eam-kpis.md, GET /api/v1/kpis/{id}/landscape (inkl. OpenAPI 3.1) und KpiScorecard.vue: Einfärbung der Systemlandschaft anhand gewählter KPI & Zielerreichung, tiefer tauchen (Drilldown) und höher steigen (Breadcrumbs / Level höher) entlang Capability L1..Lx / Domain -> Product -> Application -> SoftwareComponent -> MicroComponent inkl. Status-Pill-Schnellfilter.

## Architecture Decision Records (SPEC-0017)

- [x] Migration 0012_adrs, ADR-Domänenmodell, Validierung, Hierarchie-Rollup & Seed-ADR-Typen @status("Erledigt") #backend #adr #metamodel !high <!-- id: t-adr-01 -->
  Tabellen adr_types & architecture_decisions (Migration 0012), feste Kernfelder (title, status, component_id, related_component_ids, decision_date, deciders, context, decision) + konfigurierbare extra_sections & custom_fields, Validierung & 3 Standard-ADR-Typen in PostgresStore & MemoryStore gemäß spec/0017-architecture-decision-records.md.
- [x] Generische ADR REST API (/api/v1/adrs & /api/v1/admin/adr-types), OpenAPI 3.1 & MCP-Tools @status("Erledigt") #backend #api #mcp #adr !high <!-- id: t-adr-02 -->
  Contract-first CRUD + PATCH + ?include_descendants=true Rollup in openapi.v1.yml sowie MCP-Resources (eam://adr-types, eam://adrs/{id}) und MCP-Tools (list_adr_types, list_adrs, get_adr, upsert_adr).
- [x] Admin-UI für ADR-Typen & ADR-Sektion im Asset-Fact-Sheet (ComponentDetailView) @status("Erledigt") #frontend #admin #adr !high <!-- id: t-adr-03 -->
  AdminAdrTypesManager.vue (Tab ADR Types in AdminView.vue) sowie AssetAdrsPanel.vue in ComponentDetailView.vue inkl. Rollup-Toggle, Detail-Ansicht und dynamischem Sektions-/Feld-Editor.
- [x] Globales ADR-Verzeichnis (/adrs) & Sidebar-Navigation @status("Erledigt") #frontend #ui #adr !medium <!-- id: t-adr-04 -->
  AdrListView.vue mit Volltextsuche, Status-Filter-Pills, Typ-/Asset-Filter und neuem Sidebar-Menüpunkt in App.vue.
- [x] Einheitlicher AI-Agent Skill (OpenCode & Claude Code) für PanoptiCore ADRs @status("Erledigt") #mcp #docs #adr !medium <!-- id: t-adr-05 -->
  SKILL.md unter .claude/skills/panopticore-adr/SKILL.md und .opencode/skills/panopticore-adr/SKILL.md für schema-konforme ADR-Erstellung via MCP.

## Quality Seal & Asset Ownership (SPEC-0018)

- [x] Migration 0013_quality_seal_and_owner, Domänenmodell & Store-Implementierung @status("Erledigt") #backend #quality-seal #metamodel !high <!-- id: t-qseal-01 -->
  Erweiterung von components um owner_user_id und quality_seal_* Felder sowie Tabelle quality_seal_settings (Migration 0013), Zustandsautomat (unverified/valid/broken) für Assets ab Application aufwärts, Bestätigungs- & Intervall-Logik in PostgresStore & MemoryStore sowie KPI-Update (meta:has_owner, meta:quality_seal_valid) gemäß spec/0018-quality-seal-and-asset-ownership.md.
- [x] Quality Seal REST API, User-Suche, Filter-Engine & MCP-Tools @status("Erledigt") #backend #api #mcp #filter #quality-seal !high <!-- id: t-qseal-02 -->
  User-Suche (GET /api/v1/users?q=...), Bestätigungs-Endpunkt (POST /api/v1/components/{id}/quality-seal/confirm), Admin-Endpunkte (/api/v1/admin/quality-seal/settings & /assets), Filter-Pushdown (quality_seal_status, quality_seal_expires_at, owner_user_id) in filter_eval.go & postgres.go, Inventory-Spalten, OpenAPI 3.1 & MCP-Tool confirm_quality_seal.
- [x] E-Mail-Benachrichtigungsdienst (internal/mail) & Quality Seal Scheduler @status("Erledigt") #backend #mail #quality-seal !high <!-- id: t-qseal-03 -->
  Mailer-Abstraktion (SMTPMailer + LogMailer-Fallback), Hintergrund-Worker (StartQualitySealScheduler) für automatischen Siegelbruch nach Ablauf sowie einmalige 14-Tage-Vorab-Erinnerung per E-Mail an den zugewiesenen Owner inkl. Unit-Tests mit Mock-Mailer.
- [x] Fact-Sheet Owner-Picker, Quality Seal Panel & Inventory-Filter im Frontend @status("Erledigt") #frontend #onyx #filter #quality-seal !high <!-- id: t-qseal-04 -->
  Durchsuchbarer Owner-Picker und Quality-Seal-Status/Bestätigungs-Panel in ComponentDetailView.vue sowie Filter-Regeln (quality_seal_status, quality_seal_expires_at, owner_user_id) in AdvancedFilterBar.vue und Spalten/Badges in InventoryView.vue inkl. DE/EN i18n.
- [x] Admin-UI für globales & individuelles Quality-Seal-Intervall (/admin) @status("Erledigt") #frontend #admin #onyx #quality-seal !medium <!-- id: t-qseal-05 -->
  Neuer Admin-Tab "Qualitätssiegel" (AdminQualitySealManager.vue) in AdminView.vue zur Konfiguration des globalen Standard-Intervalls und der individuellen Bestätigungsintervalle je Asset ab Application aufwärts.

## Linux Server Operations Scripts (SPEC-0019)

- [x] Produktions-Compose & Env-Template (deploy/docker-compose.yml & deploy/.env.example) @status("Erledigt") #deploy #ops #docker !high <!-- id: t-ops-01 -->
  Erweiterung von deploy/docker-compose.yml um .env-Integration, restart: unless-stopped, Healthchecks und SMTP/Quality-Seal-Variablen sowie Erstellung von deploy/.env.example und deploy/scripts/lib/common.sh gemäß spec/0019-linux-server-ops-scripts.md.
- [x] Installations- & Update-Skripte (deploy/scripts/install.sh & update.sh) @status("Erledigt") #deploy #ops #bash !high <!-- id: t-ops-02 -->
  Implementierung von install.sh (Voraussetzungs-Checks, Secret-Generierung mit chmod 600, Git-Checkout, Compose Build/Start, Health-Polling) und update.sh (Pre-Update-Backup, Git Fetch/Pull, Rebuild/Restart, Rollback-Hinweise).
- [x] Backup-, Restore-Skripte & Ops-Dokumentation (backup.sh, restore.sh, deploy/README.md) @status("Erledigt") #deploy #ops #bash !high <!-- id: t-ops-03 -->
  Implementierung von backup.sh (pg_dump -Fc + .env + sha256sum metadata.txt + Retention), restore.sh (Checksummen-Validierung, Service-Stop, pg_restore, Restart & Healthcheck), ShellCheck-Prüfung und deploy/README.md.

## Operator & User Documentation (SPEC-0020)

- [x] VitePress-Setup & Harbor-Mint-Theme (`docs/.vitepress/`) @status("Erledigt") #docs #frontend #design !high <!-- id: t-doc-01 -->
  Einrichtung von VitePress inkl. Mermaid-Plugin, lokaler Suche, Geist/Geist-Mono-Fonts und Harbor-Mint-Theme (Light/Dark-Parität zu mokka-theme.css) gemäß spec/0020-operator-and-user-documentation.md.
- [x] Benutzer-, Admin- & Integrations-Dokumentation (`docs/user-guide/`, `docs/admin-guide/`, `docs/integrations/`) @status("Erledigt") #docs #api #mcp !high <!-- id: t-doc-02 -->
  Englische Dokumentation aller Anwender- und Admin-Workflows (Inventory, Filter, Capability Maps, ARM, ADRs, SBOM, Quality Seal) sowie REST-API & MCP-Guide inkl. Screenshot-Leitfaden.
- [x] Betreiber-Dokumentation (Docker Compose, Kubernetes & Cloud Foundry) + `deploy/cf/` @status("Erledigt") #docs #ops #k8s #cloudfoundry !high <!-- id: t-doc-03 -->
  Betreiberhandbuch für Architektur, Env-Vars, Backup/Restore, Docker Compose, Kubernetes und Cloud Foundry inkl. deploy/cf/manifest.yml & Staticfile.
- [x] GitHub Pages CI/CD-Workflow (`.github/workflows/docs.yml`) & Build-Verifikation @status("Erledigt") #docs #ci #github-pages !high <!-- id: t-doc-04 -->
  GitHub Actions Workflow für automatischen VitePress-Build, Dead-Link-Check und Deployment auf GitHub Pages sowie erfolgreiche lokale Build-Prüfung.

## Harbor UI Consistency (SPEC-0021)

- [x] Harbor-UI-Schicht & `pc-*`-Primitive (`harbor-ui.css`, `PageHeader.vue`) @status("Erledigt") #frontend #design !high <!-- id: t-ui-01 -->
  Token-Brücke Onyx → Harbor, globale Styles für Buttons/Tabs/Tags/Tabellen/native Controls/Vue Flow sowie gemeinsame Primitive gemäß spec/0021-harbor-ui-consistency.md.
- [x] Masken auf einheitliche Muster umstellen (Dashboard, Inventar, Detail, ADRs, SBOM, Capability Map, ARM) @status("Erledigt") #frontend #ux !high <!-- id: t-ui-02 -->
  PageHeader, einzeilige Toolbars mit Live-Suche, Dialoge für Anlegen/Bearbeiten, Icon-Aktionen, RouterLinks, gemeinsames `AdrForm.vue`.
- [x] Admin als Einstellungs-Layout inkl. Untermasken @status("Erledigt") #frontend #admin !high <!-- id: t-ui-03 -->
  Gruppierte Sub-Navigation (Metamodell/Governance/Daten) mit `?section=`-Deeplinks, Dialoge für Ebenen, Elementtypen, Attribute, Attribut-Sets, KPIs, ADR-Typen; überarbeitete Qualitätssiegel-, Spalten- und CSV-Import-Masken.
- [x] Löschbestätigung, vollständige DE/EN-i18n & echter Typecheck @status("Erledigt") #frontend #i18n #qa !high <!-- id: t-ui-04 -->
  `ConfirmDialog.vue` + `confirmDelete()` für alle Löschaktionen, hartkodierte englische Texte in i18n verschoben, `npm run typecheck` prüft jetzt `tsconfig.app.json` (alle Fehler behoben).

## Harbor-Komponenten statt Onyx (SPEC-0022)

- [x] Harbor-Komponenten, Typen, lokale Icons & Unit-Tests (`frontend/src/components/ui/`) @status("Erledigt") #frontend #design !high <!-- id: t-hui-01 -->
  HButton, HIconButton, HTag, HTable, HField/HInput, HTabs/HTab, HCard, HIcon gemäß spec/0022-harbor-vue-component-library.md; Dev-Abhängigkeiten `@vue/test-utils` und `happy-dom`.
- [x] Gemeinsame Komponenten umstellen (Dialoge, ADR-Formular, Filter, SBOM, Relationen) @status("Erledigt") #frontend !high <!-- id: t-hui-02 -->
- [x] Views umstellen (Dashboard, ADRs, Capability Map, ARM inkl. `arm/layout.ts`, Inventar, Detail) @status("Erledigt") #frontend #vue-flow !high <!-- id: t-hui-03 -->
- [x] Admin-Masken umstellen @status("Erledigt") #frontend #admin !high <!-- id: t-hui-04 -->
- [x] Onyx entfernen (Pakete, Token-Brücke, Overrides, Vite-Chunk) & Abnahme hell/dunkel, DE/EN, Tastatur @status("Erledigt") #frontend #qa !high <!-- id: t-hui-05 -->
- [x] Doku-Screenshots neu aufnehmen, AGENTS.md & ARCHITECTURE.MD abschließen @status("Erledigt") #docs !medium <!-- id: t-hui-06 -->

## UI-Prüfung aller Seiten (SPEC-0021)

- [x] Warnung bei ungespeicherten Änderungen, Filter erst beim Anwenden, feste Dialog-Buttons, Namen in Löschdialogen @status("Erledigt") #frontend #ux !high <!-- id: t-uir-01 -->
- [x] Inventar-Tabelle & Baum, Capability-Graph mit ARM-Layout, Tabs in der URL, Impact-Analyse @status("Erledigt") #frontend #ux !high <!-- id: t-uir-02 -->
- [x] Button-Positionen, übersetzte Werte & Datumsformate, CSV-Import, Bedienhilfen, schmale Bildschirme @status("Erledigt") #frontend #i18n !medium <!-- id: t-uir-03 -->

## Lokale User-Verwaltung & Rollen (SPEC-0023)

- [x] Migration 0015, Domänenmodell, Stores, Bootstrap-Regel & `-reset-admin` @status("Erledigt") #backend #auth !high <!-- id: t-usr-01 -->
  Gemäß spec/0023-local-user-management.md; PostgresStore und MemoryStore.
- [x] Sitzungen: Prüfung je Request, `session_version`, PAT-Rollengrenze, erzwungener Passwortwechsel @status("Erledigt") #backend #auth !high <!-- id: t-usr-02 -->
- [x] REST-Endpunkte, OpenAPI & Idempotency-Anpassung @status("Erledigt") #backend #api !high <!-- id: t-usr-03 -->
- [x] Rollenabhängige Oberfläche & Route-Guard @status("Erledigt") #frontend #auth !high <!-- id: t-usr-04 -->
- [x] Admin-Bereich „Benutzer“, erster Login & Konto-Menü @status("Erledigt") #frontend #admin !high <!-- id: t-usr-05 -->
- [x] Rollen-Routentest, Integrationstests & Anleitungen @status("Erledigt") #qa #docs !medium <!-- id: t-usr-06 -->

## Teams, Mitarbeiter & Organigramm (SPEC-0024)

- [x] ADR-0007, Migration 0016, Domänenmodell & Stores @status("Erledigt") #backend !high <!-- id: t-org-01 -->
  Gemäß spec/0024-teams-employees-and-org-chart.md; PostgresStore und MemoryStore.
- [x] Berichtslinie mit Zyklusprüfung, Teamleitung & Mitgliedschaften @status("Erledigt") #backend !high <!-- id: t-org-02 -->
- [x] REST-Endpunkte für Mitarbeiter, Teams, Tags, Standorte & Rollen, OpenAPI @status("Erledigt") #backend #api !high <!-- id: t-org-03 -->
- [x] Massen-Endpunkt, CSV-Import & -Export @status("Erledigt") #backend #api !medium <!-- id: t-org-04 -->
- [x] Organigramm-Endpunkt für Aufbau- und Produkt-Organisation mit Filtern @status("Erledigt") #backend #api !high <!-- id: t-org-05 -->
- [x] Oberfläche: Mitarbeiter, Teams, Admin-Listen, Produkt- & Team-Fact-Sheet @status("Erledigt") #frontend !high <!-- id: t-org-06 -->
- [x] Oberfläche: Organigramm mit Filtern, Details, Baumliste & SVG-Export @status("Erledigt") #frontend !high <!-- id: t-org-07 -->
- [x] Rollen-Routentest, Integrationstests & Anleitungen @status("Erledigt") #qa #docs !medium <!-- id: t-org-08 -->

## Single Sign-On (SPEC-0028)

- [ ] ADR, Auswertung von AUTH_PROVIDER, Konfigurationsprüfung & /auth/config @status("Offen") #backend #frontend !high <!-- id: t-sso-01 -->
- [ ] Migration, Konten bei Erstanmeldung, Übernahme lokaler Konten & Rollen aus Gruppen @status("Offen") #backend !high <!-- id: t-sso-02 -->
- [ ] Anmeldeablauf mit PKCE, Prüfungen & Tests gegen simulierten IdP @status("Offen") #backend #security !high <!-- id: t-sso-03 -->
- [ ] Sitzungsgrenze, Abmeldung, PAT-Prüfung & Notfallkonto @status("Offen") #backend #security !high <!-- id: t-sso-04 -->
- [ ] Oberfläche: Anmeldung, Kein Zugriff, Benutzerverwaltung im OIDC-Modus @status("Offen") #frontend !high <!-- id: t-sso-05 -->
- [ ] Keycloak-Profil, Anleitungen & Korrektur der Token-Aussagen @status("Offen") #docs #deploy !medium <!-- id: t-sso-06 -->
- [ ] Test mit dem Unternehmens-IdP @status("Offen") #testing !high <!-- id: t-sso-07 -->
- [ ] Stufe 2: IdP-Tokens für Maschinen & MCP @status("Offen") #backend #mcp !low <!-- id: t-sso-08 -->

## Technologie-Risiko & Support-Ende (SPEC-0026)

- [x] Datenquelle prüfen, ADR, Migration, Technologie-Katalog & eigene Einträge @status("Erledigt") #backend !high <!-- id: t-tech-01 -->
  Gemäß spec/0026-technology-risk.md.
- [x] Katalog-Abruf, Datei-Upload & Schutzmechanismen @status("Erledigt") #backend #security !high <!-- id: t-tech-02 -->
- [x] Zuordnung zu BOM-Einträgen, Risikoberechnung & Vererbung @status("Erledigt") #backend !high <!-- id: t-tech-03 -->
- [x] Filter, Spalte, KPI, Heatmap & MCP @status("Erledigt") #backend #api !medium <!-- id: t-tech-04 -->
- [x] Oberfläche: Technologien, Fact Sheet & Admin, Anleitungen @status("Erledigt") #frontend #docs !high <!-- id: t-tech-05 -->
- [x] Stufe 2: Schwachstellen @status("Erledigt") #backend #frontend !low <!-- id: t-tech-06 -->

## Umfragen & Aufgaben (SPEC-0027)

- [x] Link in der Qualitätssiegel-Mail korrigieren @status("Erledigt") #backend #bug !high <!-- id: t-srv-01 -->
  Gemäß spec/0027-surveys-and-tasks.md.
- [x] ADR, Migration, Aufgaben mit Quellen Manuell & Qualitätssiegel @status("Erledigt") #backend #frontend !high <!-- id: t-srv-02 -->
- [x] Tägliche Sammelmail & Benachrichtigungseinstellungen @status("Erledigt") #backend #frontend !medium <!-- id: t-srv-03 -->
- [x] Umfragen: Editor, Vorschau, Empfänger & Start @status("Erledigt") #backend #frontend !high <!-- id: t-srv-04 -->
- [x] Umfragen: Beantworten, Weiterleiten, Übernahme & Vorschläge @status("Erledigt") #backend #frontend !high <!-- id: t-srv-05 -->
- [x] Umfragen: Auswertung, Erinnerungen, CSV-Export & Anleitungen @status("Erledigt") #frontend #docs !medium <!-- id: t-srv-06 -->

## Roadmap, Vorhaben & Szenarien (SPEC-0025)

- [x] ADR, Migration, Berechnung der Landschaft zu einem Datum @status("Erledigt") #backend !high <!-- id: t-road-01 -->
  Gemäß spec/0025-roadmap-and-scenarios.md.
- [x] Lebenszyklus-Daten & Planabweichungen @status("Erledigt") #backend #frontend !high <!-- id: t-road-02 -->
- [x] Vorhaben, geplante Änderungen, Nachfolger & Konflikte @status("Erledigt") #backend #api !high <!-- id: t-road-03 -->
- [x] Oberfläche: Zeitachse, Vorhaben & Stichtag, Anleitungen @status("Erledigt") #frontend #docs !high <!-- id: t-road-04 -->
- [x] Stufe 2: Szenarien, Vergleich & Freigabe @status("Erledigt") #backend #frontend !medium <!-- id: t-road-05 -->

## Abgeschlossene Meilensteine

- [x] Phase 1: Foundation, Governance, ADRs & Scaffolding (v0.1.0) @status("Erledigt") #phase1 !high <!-- id: t-p1-01 -->
  Monorepo-Struktur, Go-Backend (SchwarzIT/go-template), Vue 3 + Onyx Frontend, Docker Compose, PLAN.MD, ARCHITECTURE.MD, ADR 0001-0005, spec/0001-arm-diagram-auto-generation.md.
- [x] Phase 2: Meta-Modell, 3-Layer Versioning, Lean Auth & Core Onyx UI (v0.2.0) @status("Erledigt") #phase2 !high <!-- id: t-p2-01 -->
  Migration 0001_init, PostgresStore & MemoryStore, LocalAuthenticator + RBAC, /api/v1 CRUD + If-Match Optimistic Locking + Version History, Onyx Login/Inventory/Detail UI.
- [x] Phase 3: Auto ARM Diagramme, Capability Map, Impact-Analyse, Icon/Darkmode/i18n (v0.3.0) @status("Erledigt") #phase3 !high <!-- id: t-p3-01 -->
  ARM Generator (Product & Domain), Vue Flow + elkjs Auto-Layout, Live vs. Pinned Diagrams, SVG Export, Capability Map, N-Hop Impact Analysis, PanoptiCore Favicon/Logo, Light/Dark/Auto & DE/EN i18n, Relations-Klarnamen mit Links.
