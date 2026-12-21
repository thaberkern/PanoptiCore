DROP TABLE IF EXISTS quality_seal_settings;

DROP INDEX IF EXISTS idx_components_quality_seal_status;
DROP INDEX IF EXISTS idx_components_owner_user_id;

ALTER TABLE components
    DROP COLUMN IF EXISTS quality_seal_reminder_sent_at,
    DROP COLUMN IF EXISTS quality_seal_expires_at,
    DROP COLUMN IF EXISTS quality_seal_confirmed_by,
    DROP COLUMN IF EXISTS quality_seal_confirmed_at,
    DROP COLUMN IF EXISTS quality_seal_interval_days,
    DROP COLUMN IF EXISTS quality_seal_status,
    DROP COLUMN IF EXISTS owner_user_id;
