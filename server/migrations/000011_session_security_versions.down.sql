DROP INDEX idx_auth_sessions_pending_access;
ALTER TABLE auth_sessions DROP COLUMN access_pending_at;
ALTER TABLE auth_sessions DROP COLUMN tenant_sv;
ALTER TABLE auth_sessions DROP COLUMN user_sv;
