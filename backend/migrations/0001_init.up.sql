-- PanotpiCore 0001_init.up.sql
-- Canonical EAM + Schwarz ARM Meta-Model & 3-Layer Versioning Schema

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. Users (Phase 1 local auth; Phase 2 OIDC maps external sub -> roles)
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    roles TEXT[] NOT NULL DEFAULT ARRAY['Viewer']::TEXT[],
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Meta-Model Registries
CREATE TABLE IF NOT EXISTS meta_types (
    key TEXT PRIMARY KEY,
    label TEXT NOT NULL,
    layer TEXT NOT NULL, -- Business | Organization | Application | Data | Technology | Visual
    description TEXT NOT NULL DEFAULT '',
    schema JSONB NOT NULL DEFAULT '{}'::JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS meta_relation_types (
    key TEXT PRIMARY KEY,
    label TEXT NOT NULL,
    source_types TEXT[] NOT NULL,
    target_types TEXT[] NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Components (Fact Sheets)
CREATE TABLE IF NOT EXISTS components (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    type TEXT NOT NULL REFERENCES meta_types(key),
    parent_id UUID NULL REFERENCES components(id) ON DELETE SET NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    lifecycle_phase TEXT NOT NULL DEFAULT 'Active',
    lifecycle_dates JSONB NOT NULL DEFAULT '{}'::JSONB,
    owner_team_id UUID NULL REFERENCES components(id) ON DELETE SET NULL,
    tags TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[],
    attributes JSONB NOT NULL DEFAULT '{}'::JSONB,
    version BIGINT NOT NULL DEFAULT 1,
    deleted_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    search_vector TSVECTOR GENERATED ALWAYS AS (
        setweight(to_tsvector('simple', coalesce(name, '')), 'A') ||
        setweight(to_tsvector('simple', coalesce(description, '')), 'B') ||
        setweight(to_tsvector('simple', coalesce(type, '')), 'C')
    ) STORED
);

CREATE INDEX IF NOT EXISTS idx_components_type ON components(type) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_components_lifecycle ON components(lifecycle_phase) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_components_parent ON components(parent_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_components_owner_team ON components(owner_team_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_components_tags ON components USING GIN(tags) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_components_search ON components USING GIN(search_vector);

-- 4. Append-only Component Version History
CREATE TABLE IF NOT EXISTS component_versions (
    entity_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    version BIGINT NOT NULL,
    snapshot JSONB NOT NULL,
    changed_by TEXT NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    change_reason TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (entity_id, version)
);

-- 5. Directed Relations (Graph Edges)
CREATE TABLE IF NOT EXISTS relations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    target_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    relation_type TEXT NOT NULL REFERENCES meta_relation_types(key),
    attributes JSONB NOT NULL DEFAULT '{}'::JSONB,
    valid_from TIMESTAMPTZ NULL,
    valid_to TIMESTAMPTZ NULL,
    version BIGINT NOT NULL DEFAULT 1,
    deleted_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_relations_source ON relations(source_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_relations_target ON relations(target_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_relations_type ON relations(relation_type) WHERE deleted_at IS NULL;

-- 6. Append-only Relation Version History
CREATE TABLE IF NOT EXISTS relation_versions (
    entity_id UUID NOT NULL REFERENCES relations(id) ON DELETE CASCADE,
    version BIGINT NOT NULL,
    snapshot JSONB NOT NULL,
    changed_by TEXT NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    change_reason TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (entity_id, version)
);

-- 7. Pinned ARM Diagrams
CREATE TABLE IF NOT EXISTS diagrams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    scope TEXT NOT NULL, -- product | domain
    root_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    filters JSONB NOT NULL DEFAULT '{}'::JSONB,
    positions JSONB NOT NULL DEFAULT '{}'::JSONB,
    version BIGINT NOT NULL DEFAULT 1,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 8. Seed Schwarz ARM + EAM Meta-Model Types
INSERT INTO meta_types (key, label, layer, description) VALUES
    ('Domain', 'Domain', 'Organization', 'Organizational grouping of teams and applications'),
    ('Team', 'Team', 'Organization', 'Accountable engineering team owning one or more applications'),
    ('Capability', 'Business Capability', 'Business', 'Hierarchical building block defining what the business does'),
    ('BusinessFunction', 'Business Function', 'Business', 'Actionable functional breakdown of a Capability'),
    ('Application', 'Application', 'Application', 'Independent ARM Macro Architecture unit (Make/Buy/Use, Standard/Platform/Module)'),
    ('Service', 'Service', 'Application', 'Exposed application interface (UI, API, or Event)'),
    ('DataObject', 'Data Object', 'Data', 'Primary managed business data object owned by an Application'),
    ('MicroComponent', 'Micro Component', 'Application', 'Independently deployable ARM Micro Architecture unit'),
    ('ITComponent', 'IT Component', 'Technology', 'Runtime, database, SaaS, or platform installation (e.g., SAP SID, STACKIT)'),
    ('Diagram', 'ARM Diagram', 'Visual', 'Saved ARM diagram layout referencing live Fact Sheets')
ON CONFLICT (key) DO NOTHING;

INSERT INTO meta_relation_types (key, label, source_types, target_types, description) VALUES
    ('OWNS_APP', 'Owns Application', ARRAY['Team'], ARRAY['Application'], '1 Team accountable for an Application'),
    ('BELONGS_TO_DOMAIN', 'Belongs to Domain', ARRAY['Team', 'Application'], ARRAY['Domain'], 'Organizational domain membership'),
    ('IMPLEMENTS_SERVICE', 'Implements Service', ARRAY['Application'], ARRAY['Service'], 'Application exposes a UI, API, or Event Service'),
    ('CONSUMES_SERVICE', 'Consumes Service', ARRAY['Application'], ARRAY['Service'], 'ARM Dependency via exposed Service'),
    ('DEPENDS_ON_APP', 'Depends on Application', ARRAY['Application'], ARRAY['Application'], 'Simplified ARM Dependency between Applications'),
    ('OWNS_DATA', 'Owns Data Object', ARRAY['Application'], ARRAY['DataObject'], 'Primary managed Data Object ownership'),
    ('EXCHANGES_DATA', 'Exchanges Data Object', ARRAY['Service'], ARRAY['DataObject'], 'Data Object exchanged through a Service'),
    ('REALIZES_FUNCTION', 'Realizes Capability / Function', ARRAY['Service', 'Application'], ARRAY['BusinessFunction', 'Capability'], 'Service or Application realizing a Business Function or Capability'),
    ('PART_OF_CAPABILITY', 'Part of Capability', ARRAY['BusinessFunction', 'Capability'], ARRAY['Capability'], 'Hierarchical Capability / Business Function parent'),
    ('RUNS_ON', 'Runs On Platform / IT Component', ARRAY['Application'], ARRAY['Application', 'ITComponent'], 'Module running on a Platform or IT Component (e.g., SAP SID, Mendix STACKIT)'),
    ('CONTAINS_COMPONENT', 'Contains Micro Component', ARRAY['Application'], ARRAY['MicroComponent'], 'Macro-to-Micro Architecture breakdown')
ON CONFLICT (key) DO NOTHING;
