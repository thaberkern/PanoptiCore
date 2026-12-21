-- PanoptiCore 0003_element_types_and_attribute_sets.up.sql
-- Mandatory per-level Element Types (Subtypes) and reusable Attribute Sets

CREATE TABLE IF NOT EXISTS element_types (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    meta_type_key TEXT NOT NULL REFERENCES meta_types(key) ON DELETE CASCADE,
    capability_level_number INT NULL REFERENCES capability_levels(level_number) ON DELETE SET NULL,
    key TEXT NOT NULL,
    label TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    color_token TEXT NOT NULL DEFAULT 'info',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (meta_type_key, key)
);

ALTER TABLE components
    ADD COLUMN IF NOT EXISTS element_type_id UUID NULL REFERENCES element_types(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_components_element_type ON components(element_type_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS attribute_sets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    key TEXT NOT NULL UNIQUE,
    label TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS attribute_set_items (
    attribute_set_id UUID NOT NULL REFERENCES attribute_sets(id) ON DELETE CASCADE,
    attribute_id UUID NOT NULL REFERENCES attribute_definitions(id) ON DELETE CASCADE,
    is_required BOOLEAN NOT NULL DEFAULT false,
    sort_order INT NOT NULL DEFAULT 0,
    PRIMARY KEY (attribute_set_id, attribute_id)
);

CREATE TABLE IF NOT EXISTS element_type_attribute_sets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    attribute_set_id UUID NOT NULL REFERENCES attribute_sets(id) ON DELETE CASCADE,
    meta_type_key TEXT NULL REFERENCES meta_types(key) ON DELETE CASCADE,
    element_type_id UUID NULL REFERENCES element_types(id) ON DELETE CASCADE,
    sort_order INT NOT NULL DEFAULT 0
);

-- Seed Default Element Types for Capability, Product, Application, SoftwareComponent, MicroComponent
INSERT INTO element_types (meta_type_key, key, label, description, color_token) VALUES
    ('Capability', 'core', 'Core Capability', 'Differentiating core business capability', 'primary'),
    ('Capability', 'supporting', 'Supporting Capability', 'Essential operational support capability', 'info'),
    ('Capability', 'enabling', 'Enabling Capability', 'Foundational enabling capability', 'neutral'),
    ('Product', 'digital', 'Digital Product', 'Customer- or business-facing digital product', 'primary'),
    ('Product', 'platform_product', 'Platform Product', 'Internal platform product serving multiple teams', 'info'),
    ('Application', 'standard', 'Standard Application', 'Standalone ARM business application', 'info'),
    ('Application', 'platform', 'Platform', 'Shared software/runtime platform (e.g. SAP, ServiceNow, STACKIT)', 'warning'),
    ('Application', 'module', 'Platform Module', 'Functional module running on a Platform', 'success'),
    ('SoftwareComponent', 'backend', 'Backend Module', 'Server-side logical software module', 'info'),
    ('SoftwareComponent', 'frontend', 'Frontend Module', 'Client-side web/UI software module', 'primary'),
    ('MicroComponent', 'api_service', 'API Service', 'Deployable HTTP/gRPC API container', 'info'),
    ('MicroComponent', 'worker', 'Background Worker', 'Async event/batch worker container', 'success'),
    ('MicroComponent', 'web_ui', 'Web UI', 'Deployable SPA/SSR frontend container', 'primary')
ON CONFLICT (meta_type_key, key) DO NOTHING;

-- Seed Platform Governance Attribute & Attribute Set attached to Application -> Platform
INSERT INTO attribute_definitions (key, label, description, field_type, options, is_heatmap_eligible) VALUES
    (
        'tenant_model',
        'Tenant Model',
        'Isolation model of a shared platform',
        'select',
        '[{"value":"MultiTenant","label":"Multi-Tenant","color":"success"},{"value":"SingleTenant","label":"Single-Tenant","color":"info"},{"value":"Dedicated","label":"Dedicated Instance","color":"warning"}]'::JSONB,
        true
    )
ON CONFLICT (key) DO NOTHING;

INSERT INTO attribute_sets (key, label, description) VALUES
    ('platform_governance', 'Platform Governance', 'Attributes specific to shared Platform applications')
ON CONFLICT (key) DO NOTHING;

INSERT INTO attribute_set_items (attribute_set_id, attribute_id, is_required, sort_order)
SELECT s.id, a.id, true, 10
FROM attribute_sets s, attribute_definitions a
WHERE s.key = 'platform_governance' AND a.key = 'tenant_model'
ON CONFLICT DO NOTHING;

INSERT INTO element_type_attribute_sets (attribute_set_id, element_type_id, sort_order)
SELECT s.id, et.id, 10
FROM attribute_sets s, element_types et
WHERE s.key = 'platform_governance' AND et.meta_type_key = 'Application' AND et.key = 'platform'
AND NOT EXISTS (
    SELECT 1 FROM element_type_attribute_sets existing
    WHERE existing.attribute_set_id = s.id AND existing.element_type_id = et.id
);
