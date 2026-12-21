-- PanoptiCore 0002_capabilities_and_attributes.up.sql
-- Configurable Capability Levels, Product/SoftwareComponent chain, and Custom Attributes

-- 1. Extended Meta-Model Types & Relations
INSERT INTO meta_types (key, label, layer, description) VALUES
    ('Product', 'Product', 'Business', 'Business/IT product realizing Capabilities and grouping Applications'),
    ('SoftwareComponent', 'Component', 'Application', 'Logical software module inside an Application')
ON CONFLICT (key) DO NOTHING;

INSERT INTO meta_relation_types (key, label, source_types, target_types, description) VALUES
    ('SUPPORTS_CAPABILITY', 'Supports Capability', ARRAY['Product'], ARRAY['Capability', 'BusinessFunction'], 'Product realizing or supporting a Capability'),
    ('CONTAINS_APPLICATION', 'Contains Application', ARRAY['Product'], ARRAY['Application'], 'Product grouping one or more Applications'),
    ('CONTAINS_MICROCOMPONENT', 'Contains Micro Component', ARRAY['SoftwareComponent', 'Application'], ARRAY['MicroComponent'], 'Component broken down into deployable Micro Components')
ON CONFLICT (key) DO NOTHING;

UPDATE meta_relation_types
SET target_types = ARRAY['SoftwareComponent', 'MicroComponent']
WHERE key = 'CONTAINS_COMPONENT';

-- 2. Global Configurable Capability Hierarchy Levels
CREATE TABLE IF NOT EXISTS capability_levels (
    level_number INT PRIMARY KEY CHECK (level_number >= 1),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    color_token TEXT NOT NULL DEFAULT 'info',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO capability_levels (level_number, name, description, color_token) VALUES
    (1, 'Level 1', 'Top-level strategic capability group', 'primary'),
    (2, 'Level 2', 'Core business capability domain', 'info'),
    (3, 'Level 3', 'Operational business capability', 'success')
ON CONFLICT (level_number) DO NOTHING;

-- 3. Custom Attribute Definitions & Per-Element Assignments
CREATE TABLE IF NOT EXISTS attribute_definitions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    key TEXT NOT NULL UNIQUE,
    label TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    field_type TEXT NOT NULL, -- text | textarea | number | checkbox | select | multiselect | radio | date | url
    options JSONB NOT NULL DEFAULT '[]'::JSONB,
    default_value JSONB NULL,
    is_heatmap_eligible BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS attribute_assignments (
    attribute_id UUID NOT NULL REFERENCES attribute_definitions(id) ON DELETE CASCADE,
    meta_type_key TEXT NOT NULL REFERENCES meta_types(key) ON DELETE CASCADE,
    is_required BOOLEAN NOT NULL DEFAULT false,
    section TEXT NOT NULL DEFAULT 'General',
    sort_order INT NOT NULL DEFAULT 0,
    PRIMARY KEY (attribute_id, meta_type_key)
);

-- 4. Seed Default Custom Attributes
INSERT INTO attribute_definitions (key, label, description, field_type, options, is_heatmap_eligible) VALUES
    (
        'hosting_model',
        'Hosting Model',
        'Deployment environment (Cloud, SaaS, Hybrid, or OnPrem)',
        'select',
        '[{"value":"Cloud","label":"Cloud","color":"success"},{"value":"SaaS","label":"SaaS","color":"info"},{"value":"Hybrid","label":"Hybrid","color":"warning"},{"value":"OnPrem","label":"OnPrem","color":"danger"}]'::JSONB,
        true
    ),
    (
        'sourcing',
        'Sourcing (Make / Buy / Use)',
        'ARM application sourcing strategy',
        'radio',
        '[{"value":"MAKE","label":"Make","color":"primary"},{"value":"BUY","label":"Buy","color":"info"},{"value":"USE","label":"Use","color":"neutral"}]'::JSONB,
        true
    ),
    (
        'business_criticality',
        'Business Criticality',
        'Impact on core business operations',
        'select',
        '[{"value":"MissionCritical","label":"Mission Critical","color":"danger"},{"value":"BusinessCritical","label":"Business Critical","color":"warning"},{"value":"Operational","label":"Operational","color":"info"},{"value":"Administrative","label":"Administrative","color":"neutral"}]'::JSONB,
        true
    ),
    (
        'gdpr_relevant',
        'GDPR / Personal Data Relevant',
        'Indicates whether personal data is processed',
        'checkbox',
        '[]'::JSONB,
        true
    )
ON CONFLICT (key) DO NOTHING;

INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
SELECT id, 'Application', false, 'Cloud & Operations', 10 FROM attribute_definitions WHERE key = 'hosting_model'
ON CONFLICT DO NOTHING;

INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
SELECT id, 'MicroComponent', false, 'Cloud & Operations', 10 FROM attribute_definitions WHERE key = 'hosting_model'
ON CONFLICT DO NOTHING;

INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
SELECT id, 'ITComponent', false, 'Cloud & Operations', 10 FROM attribute_definitions WHERE key = 'hosting_model'
ON CONFLICT DO NOTHING;

INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
SELECT id, 'Application', false, 'ARM Strategy', 20 FROM attribute_definitions WHERE key = 'sourcing'
ON CONFLICT DO NOTHING;

INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
SELECT id, 'Product', false, 'Governance', 10 FROM attribute_definitions WHERE key = 'business_criticality'
ON CONFLICT DO NOTHING;

INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
SELECT id, 'Application', false, 'Governance', 30 FROM attribute_definitions WHERE key = 'business_criticality'
ON CONFLICT DO NOTHING;

INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
SELECT id, 'Application', false, 'Compliance', 40 FROM attribute_definitions WHERE key = 'gdpr_relevant'
ON CONFLICT DO NOTHING;

INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
SELECT id, 'DataObject', false, 'Compliance', 10 FROM attribute_definitions WHERE key = 'gdpr_relevant'
ON CONFLICT DO NOTHING;
