-- Technology risk and end of support (SPEC-0026)
CREATE TABLE IF NOT EXISTS tech_products (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    vendor TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT '',
    link TEXT NOT NULL DEFAULT '',
    aliases JSONB NOT NULL DEFAULT '[]',
    purls JSONB NOT NULL DEFAULT '[]',
    source TEXT NOT NULL CHECK (source IN ('catalog', 'custom'))
);

-- Dates are a day, 'ended', 'supported' or empty for unknown.
CREATE TABLE IF NOT EXISTS tech_cycles (
    product_id TEXT NOT NULL REFERENCES tech_products(id) ON DELETE CASCADE,
    cycle TEXT NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('catalog', 'custom')),
    released_on TEXT NOT NULL DEFAULT '',
    active_support TEXT NOT NULL DEFAULT '',
    security_support TEXT NOT NULL DEFAULT '',
    extended_support TEXT NOT NULL DEFAULT '',
    latest_version TEXT NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (product_id, cycle, source)
);

-- Name, vendor and package type are stored in lower case. No product means not relevant.
CREATE TABLE IF NOT EXISTS tech_assignments (
    name TEXT NOT NULL,
    vendor TEXT NOT NULL,
    package_type TEXT NOT NULL,
    product_id TEXT NULL,
    created_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (name, vendor, package_type)
);

CREATE TABLE IF NOT EXISTS tech_risks (
    component_id UUID PRIMARY KEY REFERENCES components(id) ON DELETE CASCADE,
    level TEXT NOT NULL,
    accepted BOOLEAN NOT NULL DEFAULT FALSE,
    unknown_count INTEGER NOT NULL DEFAULT 0,
    support_end TEXT NOT NULL DEFAULT '',
    products JSONB NOT NULL DEFAULT '[]',
    cause JSONB NULL,
    next_change_on TEXT NOT NULL DEFAULT '',
    calculated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_tech_risks_level ON tech_risks (level);

CREATE TABLE IF NOT EXISTS tech_risk_acceptances (
    id UUID PRIMARY KEY,
    component_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    product_id TEXT NOT NULL,
    cycle TEXT NOT NULL,
    reason TEXT NOT NULL,
    valid_until TEXT NOT NULL,
    created_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_tech_acceptances_component ON tech_risk_acceptances (component_id);

CREATE TABLE IF NOT EXISTS tech_sources (
    key TEXT PRIMARY KEY,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    last_attempt_at TIMESTAMPTZ NULL,
    last_success_at TIMESTAMPTZ NULL,
    last_error TEXT NOT NULL DEFAULT '',
    needs_confirmation BOOLEAN NOT NULL DEFAULT FALSE,
    catalog_hash TEXT NOT NULL DEFAULT '',
    entries INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS tech_settings (
    id TEXT PRIMARY KEY,
    medium_months INTEGER NOT NULL
);

-- Findings per package URL with version (stage 2)
CREATE TABLE IF NOT EXISTS bom_vulnerabilities (
    package TEXT PRIMARY KEY,
    checked_at TIMESTAMPTZ NOT NULL,
    findings JSONB NOT NULL DEFAULT '[]'
);

-- The key stays, the name separates the application lifecycle from its technology.
UPDATE kpi_definitions SET name = 'Applications at End of Life'
WHERE key = 'eol_risk_pct' AND name = 'End-of-Life (EoL) Risk Ratio';
