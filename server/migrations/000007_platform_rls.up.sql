ALTER TABLE sys_tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE sys_tenants FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON sys_tenants;
CREATE POLICY tenant_isolation ON sys_tenants
    USING (id = nullif(current_setting('app.tenant_id', true), '')::bigint)
    WITH CHECK (id = nullif(current_setting('app.tenant_id', true), '')::bigint);

ALTER TABLE sys_tenant_packages ENABLE ROW LEVEL SECURITY;
ALTER TABLE sys_tenant_packages FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON sys_tenant_packages;
CREATE POLICY tenant_isolation ON sys_tenant_packages
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::bigint)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::bigint);
