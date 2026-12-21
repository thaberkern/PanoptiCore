CREATE TABLE IF NOT EXISTS adr_types (
    id UUID PRIMARY KEY,
    key TEXT UNIQUE NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    color_token TEXT NOT NULL DEFAULT 'info',
    allowed_meta_types TEXT[] NOT NULL DEFAULT '{}',
    extra_sections JSONB NOT NULL DEFAULT '[]'::jsonb,
    custom_fields JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE SEQUENCE IF NOT EXISTS adr_number_seq START WITH 1 INCREMENT BY 1;

CREATE TABLE IF NOT EXISTS architecture_decisions (
    id UUID PRIMARY KEY,
    adr_number INTEGER UNIQUE NOT NULL DEFAULT nextval('adr_number_seq'),
    adr_type_id UUID NOT NULL REFERENCES adr_types(id) ON DELETE RESTRICT,
    component_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    related_component_ids UUID[] NOT NULL DEFAULT '{}',
    title TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'Draft',
    decision_date DATE NULL,
    deciders TEXT NOT NULL DEFAULT '',
    context TEXT NOT NULL,
    decision TEXT NOT NULL,
    extra_sections_data JSONB NOT NULL DEFAULT '{}'::jsonb,
    custom_fields_data JSONB NOT NULL DEFAULT '{}'::jsonb,
    tags TEXT[] NOT NULL DEFAULT '{}',
    created_by TEXT NOT NULL DEFAULT '',
    updated_by TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_adrs_component ON architecture_decisions(component_id);
CREATE INDEX IF NOT EXISTS idx_adrs_type ON architecture_decisions(adr_type_id);
CREATE INDEX IF NOT EXISTS idx_adrs_status ON architecture_decisions(status);
CREATE INDEX IF NOT EXISTS idx_adrs_related_gin ON architecture_decisions USING GIN (related_component_ids);
