-- PanotpiCore 0008_inventory_columns.up.sql
-- Two-tier configurable Inventory table columns (global Admin default + per-user overrides)
-- and large-dataset (>30k artifacts) sorting/paging indexes

CREATE TABLE IF NOT EXISTS inventory_column_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    columns JSONB NOT NULL,
    default_sort_by TEXT NOT NULL DEFAULT 'updated_at',
    default_sort_dir TEXT NOT NULL DEFAULT 'desc',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Ensure at most one global default row (user_id IS NULL)
CREATE UNIQUE INDEX IF NOT EXISTS idx_inventory_columns_global_default
    ON inventory_column_configs ((user_id IS NULL))
    WHERE user_id IS NULL;

-- Performance indexes for >30,000 artifacts sorting & filtering
CREATE INDEX IF NOT EXISTS idx_components_updated_name
    ON components(updated_at DESC, name ASC)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_components_name_lower
    ON components(LOWER(name))
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_components_attributes_gin
    ON components USING GIN(attributes)
    WHERE deleted_at IS NULL;

-- Seed default global Inventory column configuration
INSERT INTO inventory_column_configs (user_id, columns, default_sort_by, default_sort_dir)
VALUES (
    NULL,
    '[
        {"key":"name","visible":true},
        {"key":"type","visible":true},
        {"key":"element_type","visible":true},
        {"key":"lifecycle_phase","visible":true},
        {"key":"version","visible":true},
        {"key":"attr:hosting_model","visible":true},
        {"key":"description","visible":true}
    ]'::JSONB,
    'updated_at',
    'desc'
)
ON CONFLICT DO NOTHING;
