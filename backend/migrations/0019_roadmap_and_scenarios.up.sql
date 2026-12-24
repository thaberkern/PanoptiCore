-- Initiatives, planned changes and scenarios (SPEC-0025)
INSERT INTO meta_types (key, label, layer, description) VALUES
    ('Initiative', 'Initiative', 'Business', 'Project or program that bundles planned changes of the landscape')
ON CONFLICT (key) DO NOTHING;

INSERT INTO meta_relation_types (key, label, source_types, target_types, description) VALUES
    ('IMPROVES_CAPABILITY', 'Improves Capability', ARRAY['Initiative'], ARRAY['Capability'], 'Initiative improving a Capability'),
    ('DEPENDS_ON_INITIATIVE', 'Depends on Initiative', ARRAY['Initiative'], ARRAY['Initiative'], 'Initiative that needs the result of another one')
ON CONFLICT (key) DO NOTHING;

-- The seeds below only run once, so changes and deletions by an admin stay.
DO $$
BEGIN
    IF to_regclass('planned_changes') IS NULL THEN
        INSERT INTO element_types (meta_type_key, key, label, description, color_token)
        SELECT v.* FROM (VALUES
            ('Initiative', 'program', 'Program', 'Bundles several projects', 'primary'),
            ('Initiative', 'project', 'Project', 'Single project with planned changes', 'info')
        ) AS v(meta_type_key, key, label, description, color_token)
        WHERE NOT EXISTS (SELECT 1 FROM element_types e WHERE e.meta_type_key = v.meta_type_key AND e.key = v.key);

        INSERT INTO attribute_definitions (key, label, description, field_type, options, is_heatmap_eligible) VALUES
            ('initiative_status', 'Status', 'Stopped initiatives have no effect on the roadmap', 'select',
             '[{"value":"Idea","label":"Idea","color":"neutral"},{"value":"Planned","label":"Planned","color":"info"},{"value":"Running","label":"Running","color":"primary"},{"value":"Completed","label":"Completed","color":"success"},{"value":"Stopped","label":"Stopped","color":"danger"}]'::JSONB, false),
            ('initiative_start', 'Start', 'First day of the initiative', 'date', '[]'::JSONB, false),
            ('initiative_end', 'End', 'Last day of the initiative', 'date', '[]'::JSONB, false)
        ON CONFLICT (key) DO NOTHING;

        INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
        SELECT d.id, 'Initiative', false, 'Planning', v.sort_order
        FROM (VALUES ('initiative_status', 10), ('initiative_start', 20), ('initiative_end', 30)) AS v(key, sort_order)
        JOIN attribute_definitions d ON d.key = v.key
        ON CONFLICT DO NOTHING;
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS scenarios (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    target_date TEXT NOT NULL,
    owner_user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    status TEXT NOT NULL CHECK (status IN ('Draft', 'InReview', 'Approved', 'Rejected')),
    initiative_id UUID NULL REFERENCES components(id) ON DELETE SET NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS scenario_editors (
    scenario_id UUID NOT NULL REFERENCES scenarios(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (scenario_id, user_id)
);

CREATE TABLE IF NOT EXISTS planned_changes (
    id UUID PRIMARY KEY,
    initiative_id UUID NULL REFERENCES components(id) ON DELETE CASCADE,
    scenario_id UUID NULL REFERENCES scenarios(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('introduce', 'change', 'replace', 'retire')),
    component_id UUID NULL REFERENCES components(id) ON DELETE CASCADE,
    -- Name of an asset that exists only in the scenario
    draft_key TEXT NOT NULL DEFAULT '',
    effective_date TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    payload JSONB NOT NULL DEFAULT '{}',
    base_version BIGINT NOT NULL DEFAULT 0,
    done_at TIMESTAMPTZ NULL,
    done_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((initiative_id IS NULL) <> (scenario_id IS NULL)),
    CHECK ((component_id IS NULL) <> (draft_key = ''))
);
CREATE INDEX IF NOT EXISTS idx_planned_changes_initiative ON planned_changes (initiative_id);
CREATE INDEX IF NOT EXISTS idx_planned_changes_scenario ON planned_changes (scenario_id);
CREATE INDEX IF NOT EXISTS idx_planned_changes_component ON planned_changes (component_id);

CREATE TABLE IF NOT EXISTS planned_change_successors (
    change_id UUID NOT NULL REFERENCES planned_changes(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    component_id UUID NULL REFERENCES components(id) ON DELETE CASCADE,
    draft_key TEXT NOT NULL DEFAULT '',
    base_version BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (change_id, position)
);
