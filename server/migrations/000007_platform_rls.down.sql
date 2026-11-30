DROP POLICY IF EXISTS tenant_isolation ON sys_tenant_packages;
ALTER TABLE sys_tenant_packages NO FORCE ROW LEVEL SECURITY;
ALTER TABLE sys_tenant_packages DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON sys_tenants;
ALTER TABLE sys_tenants NO FORCE ROW LEVEL SECURITY;
ALTER TABLE sys_tenants DISABLE ROW LEVEL SECURITY;
