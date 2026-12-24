UPDATE kpi_definitions SET name = 'End-of-Life (EoL) Risk Ratio'
WHERE key = 'eol_risk_pct' AND name = 'Applications at End of Life';
DROP TABLE IF EXISTS bom_vulnerabilities;
DROP TABLE IF EXISTS tech_settings;
DROP TABLE IF EXISTS tech_sources;
DROP TABLE IF EXISTS tech_risk_acceptances;
DROP TABLE IF EXISTS tech_risks;
DROP TABLE IF EXISTS tech_assignments;
DROP TABLE IF EXISTS tech_cycles;
DROP TABLE IF EXISTS tech_products;
