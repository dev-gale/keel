DROP INDEX IF EXISTS idx_auth_sessions_platform;
ALTER TABLE auth_sessions DROP COLUMN IF EXISTS platform_session;
