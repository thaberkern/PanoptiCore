-- PanotpiCore 0011_scaling_closure_and_jobs.up.sql
-- High-performance scaling (>10k users, >30k artifacts): pg_trgm, closure table, keyset indexes & async_jobs (SPEC-0013)

CREATE EXTENSION IF NOT EXISTS "pg_trgm";

-- 1. Materialized Hierarchy Closure Table
CREATE TABLE IF NOT EXISTS component_hierarchy_closure (
    ancestor_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    descendant_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    depth INT NOT NULL CHECK (depth >= 0),
    PRIMARY KEY (ancestor_id, descendant_id)
);

CREATE INDEX IF NOT EXISTS idx_closure_ancestor ON component_hierarchy_closure(ancestor_id, depth);
CREATE INDEX IF NOT EXISTS idx_closure_descendant ON component_hierarchy_closure(descendant_id, depth);

-- 2. Trigram, JSONB path_ops, and Keyset Pagination Indexes
CREATE INDEX IF NOT EXISTS idx_components_name_trgm
    ON components USING GIN (name gin_trgm_ops)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_components_attrs_path_ops
    ON components USING GIN (attributes jsonb_path_ops)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_components_keyset_updated
    ON components (updated_at DESC, id DESC)
    WHERE deleted_at IS NULL;

-- 3. Asynchronous Background Jobs (Bulk Import/Export & Scale Operations)
CREATE TABLE IF NOT EXISTS async_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_type TEXT NOT NULL, -- export_csv | import_csv | seed_scale
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed', 'failed')),
    progress_pct INT NOT NULL DEFAULT 0,
    total_items INT NOT NULL DEFAULT 0,
    processed_items INT NOT NULL DEFAULT 0,
    result JSONB NOT NULL DEFAULT '{}'::JSONB,
    error_message TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_async_jobs_status ON async_jobs(status, created_at DESC);
