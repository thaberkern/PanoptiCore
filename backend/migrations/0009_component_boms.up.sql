-- PanotpiCore 0009_component_boms.up.sql
-- Software Bill of Materials (SBOM) per technical component (not shown directly in main inventory)

CREATE TABLE IF NOT EXISTS component_bom_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    component_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    version TEXT NOT NULL,
    vendor TEXT NOT NULL DEFAULT '',
    package_type TEXT NOT NULL DEFAULT 'library', -- framework | library | runtime | os | container
    purl TEXT NOT NULL DEFAULT '',
    license TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT 'manual', -- manual | cyclonedx | spdx
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_bom_component_id ON component_bom_entries(component_id);
CREATE INDEX IF NOT EXISTS idx_bom_name_lower ON component_bom_entries(LOWER(name));
CREATE INDEX IF NOT EXISTS idx_bom_name_version ON component_bom_entries(LOWER(name), version);
CREATE INDEX IF NOT EXISTS idx_bom_vendor_lower ON component_bom_entries(LOWER(vendor));
