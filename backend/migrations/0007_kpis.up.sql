CREATE TABLE IF NOT EXISTS kpi_definitions (
    id UUID PRIMARY KEY,
    key TEXT UNIQUE NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT 'governance',
    calculation_type TEXT NOT NULL,
    agg_operator TEXT NULL,
    agg_field TEXT NULL,
    unit TEXT NOT NULL DEFAULT 'percent',
    direction TEXT NOT NULL DEFAULT 'higher_is_better',
    base_filter JSONB NOT NULL DEFAULT '{"combinator":"AND","rules":[]}'::jsonb,
    matching_filter JSONB NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS kpi_targets (
    id UUID PRIMARY KEY,
    kpi_id UUID NOT NULL REFERENCES kpi_definitions(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL DEFAULT 'global',
    scope_id UUID NULL,
    target_value DOUBLE PRECISION NOT NULL,
    warning_threshold DOUBLE PRECISION NOT NULL,
    critical_threshold DOUBLE PRECISION NULL,
    target_date DATE NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_kpi_targets_unique_scope
    ON kpi_targets (kpi_id, scope_type, COALESCE(scope_id, '00000000-0000-0000-0000-000000000000'::uuid));

CREATE TABLE IF NOT EXISTS kpi_snapshots (
    id UUID PRIMARY KEY,
    kpi_id UUID NOT NULL REFERENCES kpi_definitions(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL DEFAULT 'global',
    scope_id UUID NULL,
    actual_value DOUBLE PRECISION NULL,
    target_value DOUBLE PRECISION NOT NULL,
    status TEXT NOT NULL,
    numerator_count INTEGER NOT NULL DEFAULT 0,
    denominator_count INTEGER NOT NULL DEFAULT 0,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_kpi_snapshots_lookup
    ON kpi_snapshots (kpi_id, scope_type, scope_id, recorded_at DESC);
