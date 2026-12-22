ALTER TABLE users
    DROP COLUMN IF EXISTS last_login_at,
    DROP COLUMN IF EXISTS session_version,
    DROP COLUMN IF EXISTS temp_password_expires_at,
    DROP COLUMN IF EXISTS must_change_password,
    DROP COLUMN IF EXISTS is_active;
