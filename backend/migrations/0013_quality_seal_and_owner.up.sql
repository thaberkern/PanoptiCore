ALTER TABLE components
    ADD COLUMN IF NOT EXISTS owner_user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS quality_seal_status TEXT NOT NULL DEFAULT 'unverified' CHECK (quality_seal_status IN ('unverified', 'valid', 'broken')),
    ADD COLUMN IF NOT EXISTS quality_seal_interval_days INTEGER NULL CHECK (quality_seal_interval_days IS NULL OR quality_seal_interval_days > 0),
    ADD COLUMN IF NOT EXISTS quality_seal_confirmed_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS quality_seal_confirmed_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS quality_seal_expires_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS quality_seal_reminder_sent_at TIMESTAMPTZ NULL;

CREATE INDEX IF NOT EXISTS idx_components_owner_user_id
    ON components(owner_user_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_components_quality_seal_status
    ON components(quality_seal_status, quality_seal_expires_at)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS quality_seal_settings (
    id INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    default_interval_days INTEGER NOT NULL DEFAULT 180 CHECK (default_interval_days > 0),
    reminder_lead_days INTEGER NOT NULL DEFAULT 14 CHECK (reminder_lead_days >= 0),
    updated_by TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO quality_seal_settings (id, default_interval_days, reminder_lead_days)
VALUES (1, 180, 14)
ON CONFLICT (id) DO NOTHING;
