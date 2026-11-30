DROP TABLE IF EXISTS sys_role_orgs;

ALTER TABLE sys_roles DROP CONSTRAINT IF EXISTS chk_sys_roles_data_scope;

ALTER TABLE sys_roles RENAME COLUMN data_scope TO data_scope_reserved;
