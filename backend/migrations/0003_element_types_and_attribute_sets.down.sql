-- PanotpiCore 0003_element_types_and_attribute_sets.down.sql
DROP TABLE IF EXISTS element_type_attribute_sets;
DROP TABLE IF EXISTS attribute_set_items;
DROP TABLE IF EXISTS attribute_sets;
ALTER TABLE components DROP COLUMN IF EXISTS element_type_id;
DROP TABLE IF EXISTS element_types;
