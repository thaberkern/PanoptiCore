-- PanoptiCore 0010_csv_import_templates.up.sql
-- Reusable Admin CSV Import mapping templates (SPEC-0014)

CREATE TABLE IF NOT EXISTS csv_import_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    meta_type_key TEXT NOT NULL REFERENCES meta_types(key) ON DELETE CASCADE,
    hierarchy_mode TEXT NOT NULL DEFAULT 'wide', -- wide | parent_ref | flat
    duplicate_strategy TEXT NOT NULL DEFAULT 'upsert', -- upsert | skip
    column_mapping JSONB NOT NULL DEFAULT '{}'::JSONB,
    value_mapping JSONB NOT NULL DEFAULT '{}'::JSONB,
    default_values JSONB NOT NULL DEFAULT '{}'::JSONB,
    created_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
