ALTER TABLE auth_sessions
    ADD COLUMN platform_session BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX idx_auth_sessions_platform ON auth_sessions (tenant_id, platform_session, user_id);
