DROP POLICY IF EXISTS tenant_isolation ON outbox_events;
ALTER TABLE outbox_events NO FORCE ROW LEVEL SECURITY;
ALTER TABLE outbox_events DISABLE ROW LEVEL SECURITY;
DROP TABLE outbox_events;
ALTER TABLE sys_tenants DROP COLUMN security_version;
ALTER TABLE sys_users DROP COLUMN security_version;
