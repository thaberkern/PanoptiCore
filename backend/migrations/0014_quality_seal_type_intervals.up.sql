CREATE TABLE IF NOT EXISTS quality_seal_type_intervals (
    id UUID PRIMARY KEY,
    meta_type_key TEXT NOT NULL,
    capability_level_number INTEGER NULL,
    interval_days INTEGER NOT NULL CHECK (interval_days > 0),
    updated_by TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_qseal_type_intervals_unique
    ON quality_seal_type_intervals (meta_type_key, COALESCE(capability_level_number, 0));
