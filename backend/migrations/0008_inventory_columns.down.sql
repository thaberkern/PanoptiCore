-- PanotpiCore 0008_inventory_columns.down.sql
DROP INDEX IF EXISTS idx_components_attributes_gin;
DROP INDEX IF EXISTS idx_components_name_lower;
DROP INDEX IF EXISTS idx_components_updated_name;
DROP INDEX IF EXISTS idx_inventory_columns_global_default;
DROP TABLE IF EXISTS inventory_column_configs;
