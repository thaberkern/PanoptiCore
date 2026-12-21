-- PanoptiCore 0005_saved_filters.up.sql
-- Personal and team-shared Advanced Filter presets

CREATE TABLE IF NOT EXISTS saved_filters (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    scope TEXT NOT NULL CHECK (scope IN ('inventory', 'capabilities')),
    owner_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    is_shared BOOLEAN NOT NULL DEFAULT false,
    filter JSONB NOT NULL DEFAULT '{"combinator":"AND","rules":[]}'::JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_saved_filters_scope ON saved_filters(scope);
CREATE INDEX IF NOT EXISTS idx_saved_filters_owner ON saved_filters(owner_user_id);
