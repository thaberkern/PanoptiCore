UPDATE meta_relation_types
SET source_types = array_remove(source_types, 'Product')
WHERE key = 'BELONGS_TO_DOMAIN';
DROP TABLE IF EXISTS team_leads;
DROP TABLE IF EXISTS team_members;
DROP TABLE IF EXISTS employee_tag_assignments;
DROP TABLE IF EXISTS employees;
DROP TABLE IF EXISTS org_roles;
DROP TABLE IF EXISTS employee_tags;
DROP TABLE IF EXISTS locations;
