-- Teams, employees and organization chart (SPEC-0024)
CREATE TABLE IF NOT EXISTS locations (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    city TEXT NOT NULL DEFAULT '',
    country_code CHAR(2) NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_locations_name ON locations (LOWER(name));

CREATE TABLE IF NOT EXISTS employee_tags (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_employee_tags_name ON employee_tags (LOWER(name));

CREATE TABLE IF NOT EXISTS org_roles (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_org_roles_name ON org_roles (LOWER(name));

-- Deferred constraints allow a synchronization to swap values between employees.
CREATE TABLE IF NOT EXISTS employees (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    email TEXT NOT NULL CHECK (email = LOWER(email)),
    location_id UUID NULL REFERENCES locations(id),
    org_role_id UUID NULL REFERENCES org_roles(id),
    manager_id UUID NULL REFERENCES employees(id) DEFERRABLE INITIALLY DEFERRED,
    external_id TEXT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT employees_email_key UNIQUE (email) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT employees_external_id_key UNIQUE (external_id) DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE IF NOT EXISTS employee_tag_assignments (
    employee_id UUID NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    tag_id UUID NOT NULL REFERENCES employee_tags(id),
    PRIMARY KEY (employee_id, tag_id)
);

CREATE TABLE IF NOT EXISTS team_members (
    employee_id UUID NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    team_id UUID NOT NULL REFERENCES components(id) ON DELETE CASCADE,
    is_home BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (employee_id, team_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_team_members_home ON team_members (employee_id) WHERE is_home;
CREATE INDEX IF NOT EXISTS idx_team_members_team ON team_members (team_id);

CREATE TABLE IF NOT EXISTS team_leads (
    team_id UUID PRIMARY KEY REFERENCES components(id) ON DELETE CASCADE,
    employee_id UUID NOT NULL REFERENCES employees(id) ON DELETE CASCADE
);

UPDATE meta_relation_types
SET source_types = array_append(source_types, 'Product')
WHERE key = 'BELONGS_TO_DOMAIN' AND NOT ('Product' = ANY(source_types));
