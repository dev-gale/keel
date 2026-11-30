ALTER TABLE sys_roles RENAME COLUMN data_scope_reserved TO data_scope;

UPDATE sys_roles
SET data_scope = 'all'
WHERE data_scope IS NULL OR data_scope NOT IN ('all', 'custom_org', 'org', 'org_children', 'self');

ALTER TABLE sys_roles
    ADD CONSTRAINT chk_sys_roles_data_scope
    CHECK (data_scope IN ('all', 'custom_org', 'org', 'org_children', 'self'));

CREATE TABLE sys_role_orgs (
    tenant_id BIGINT NOT NULL,
    role_id BIGINT NOT NULL REFERENCES sys_roles(id) ON DELETE CASCADE,
    org_id BIGINT NOT NULL REFERENCES sys_orgs(id) ON DELETE CASCADE,
    PRIMARY KEY (tenant_id, role_id, org_id)
);
CREATE INDEX idx_role_orgs_org ON sys_role_orgs (tenant_id, org_id);
