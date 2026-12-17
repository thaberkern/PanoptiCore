-- PanotpiCore 0004_subscriptions.up.sql
-- Generic Fact Sheet & Capability Level Subscriptions (Responsible / Accountable / Observer)

CREATE TABLE IF NOT EXISTS subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    component_id UUID NULL REFERENCES components(id) ON DELETE CASCADE,
    capability_level_number INT NULL REFERENCES capability_levels(level_number) ON DELETE CASCADE,
    user_id UUID NULL REFERENCES users(id) ON DELETE CASCADE,
    external_subject TEXT NOT NULL DEFAULT '',
    user_email TEXT NOT NULL DEFAULT '',
    user_display_name TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL CHECK (role IN ('Responsible', 'Accountable', 'Observer')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (component_id IS NOT NULL OR capability_level_number IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS idx_subscriptions_component ON subscriptions(component_id);
CREATE INDEX IF NOT EXISTS idx_subscriptions_user ON subscriptions(user_id);
CREATE INDEX IF NOT EXISTS idx_subscriptions_level ON subscriptions(capability_level_number);
