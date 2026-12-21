-- PanoptiCore 0011_scaling_closure_and_jobs.down.sql
DROP TABLE IF EXISTS async_jobs;
DROP INDEX IF EXISTS idx_components_keyset_updated;
DROP INDEX IF EXISTS idx_components_attrs_path_ops;
DROP INDEX IF EXISTS idx_components_name_trgm;
DROP TABLE IF EXISTS component_hierarchy_closure;
