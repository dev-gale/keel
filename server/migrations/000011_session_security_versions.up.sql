ALTER TABLE auth_sessions ADD COLUMN user_sv BIGINT NOT NULL DEFAULT 0;
ALTER TABLE auth_sessions ADD COLUMN tenant_sv BIGINT NOT NULL DEFAULT 0;
ALTER TABLE auth_sessions ADD COLUMN access_pending_at TIMESTAMPTZ;
CREATE INDEX idx_auth_sessions_pending_access ON auth_sessions (access_pending_at)
    WHERE access_pending_at IS NOT NULL AND revoked_at IS NULL;
