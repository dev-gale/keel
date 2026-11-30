-- Composite uniqueness anchors for tenant-consistent foreign keys.
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_id_tenant ON sys_users (id, tenant_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_roles_id_tenant ON sys_roles (id, tenant_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_orgs_id_tenant ON sys_orgs (id, tenant_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_positions_id_tenant ON sys_positions (id, tenant_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_menus_id_tenant ON sys_menus (id, tenant_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_apis_id_tenant ON sys_apis (id, tenant_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_dict_types_id_tenant ON sys_dict_types (id, tenant_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_jobs_id_tenant ON sys_jobs (id, tenant_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_sessions_id_tenant ON auth_sessions (id, tenant_id);

-- Organizational hierarchy and user ownership.
ALTER TABLE sys_orgs
    ADD CONSTRAINT fk_orgs_parent_tenant FOREIGN KEY (parent_id, tenant_id) REFERENCES sys_orgs (id, tenant_id);
ALTER TABLE sys_menus
    ADD CONSTRAINT fk_menus_parent_tenant FOREIGN KEY (parent_id, tenant_id) REFERENCES sys_menus (id, tenant_id);
ALTER TABLE sys_users
    ADD CONSTRAINT fk_users_org_tenant FOREIGN KEY (org_id, tenant_id) REFERENCES sys_orgs (id, tenant_id);
ALTER TABLE sys_dict_items
    ADD CONSTRAINT fk_dict_items_type_tenant FOREIGN KEY (dict_type_id, tenant_id) REFERENCES sys_dict_types (id, tenant_id);

-- Authorization relations.
ALTER TABLE sys_user_roles
    ADD CONSTRAINT fk_user_roles_user_tenant FOREIGN KEY (user_id, tenant_id) REFERENCES sys_users (id, tenant_id) ON DELETE CASCADE,
    ADD CONSTRAINT fk_user_roles_role_tenant FOREIGN KEY (role_id, tenant_id) REFERENCES sys_roles (id, tenant_id) ON DELETE CASCADE;
ALTER TABLE sys_user_positions
    ADD CONSTRAINT fk_user_positions_user_tenant FOREIGN KEY (user_id, tenant_id) REFERENCES sys_users (id, tenant_id) ON DELETE CASCADE,
    ADD CONSTRAINT fk_user_positions_position_tenant FOREIGN KEY (position_id, tenant_id) REFERENCES sys_positions (id, tenant_id) ON DELETE CASCADE;
ALTER TABLE sys_role_menus
    ADD CONSTRAINT fk_role_menus_role_tenant FOREIGN KEY (role_id, tenant_id) REFERENCES sys_roles (id, tenant_id) ON DELETE CASCADE,
    ADD CONSTRAINT fk_role_menus_menu_tenant FOREIGN KEY (menu_id, tenant_id) REFERENCES sys_menus (id, tenant_id) ON DELETE CASCADE;
ALTER TABLE sys_menu_apis
    ADD CONSTRAINT fk_menu_apis_menu_tenant FOREIGN KEY (menu_id, tenant_id) REFERENCES sys_menus (id, tenant_id) ON DELETE CASCADE,
    ADD CONSTRAINT fk_menu_apis_api_tenant FOREIGN KEY (api_id, tenant_id) REFERENCES sys_apis (id, tenant_id) ON DELETE CASCADE;
ALTER TABLE sys_role_orgs
    ADD CONSTRAINT fk_role_orgs_role_tenant FOREIGN KEY (role_id, tenant_id) REFERENCES sys_roles (id, tenant_id) ON DELETE CASCADE,
    ADD CONSTRAINT fk_role_orgs_org_tenant FOREIGN KEY (org_id, tenant_id) REFERENCES sys_orgs (id, tenant_id) ON DELETE CASCADE;

-- Session and identity ownership. Platform control sessions are intentionally
-- bound to a target tenant while owned by a platform user in tenant 1, so the
-- session->user lookup is validated by the application instead of a composite
-- foreign key. The tenant-scoped session anchor still protects refresh tokens.
ALTER TABLE auth_refresh_tokens
    ADD CONSTRAINT fk_refresh_sessions_tenant FOREIGN KEY (session_id, tenant_id) REFERENCES auth_sessions (id, tenant_id) ON DELETE CASCADE;
ALTER TABLE auth_factors
    ADD CONSTRAINT fk_factors_user_tenant FOREIGN KEY (user_id, tenant_id) REFERENCES sys_users (id, tenant_id) ON DELETE CASCADE;
ALTER TABLE auth_identities
    ADD CONSTRAINT fk_identities_user_tenant FOREIGN KEY (user_id, tenant_id) REFERENCES sys_users (id, tenant_id) ON DELETE CASCADE;
ALTER TABLE sys_job_runs
    ADD CONSTRAINT fk_job_runs_job_tenant FOREIGN KEY (job_id, tenant_id) REFERENCES sys_jobs (id, tenant_id) ON DELETE CASCADE;
