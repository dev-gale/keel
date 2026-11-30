ALTER TABLE sys_job_runs DROP CONSTRAINT IF EXISTS fk_job_runs_job_tenant;
ALTER TABLE auth_identities DROP CONSTRAINT IF EXISTS fk_identities_user_tenant;
ALTER TABLE auth_factors DROP CONSTRAINT IF EXISTS fk_factors_user_tenant;
ALTER TABLE auth_refresh_tokens DROP CONSTRAINT IF EXISTS fk_refresh_sessions_tenant;
ALTER TABLE sys_role_orgs
    DROP CONSTRAINT IF EXISTS fk_role_orgs_role_tenant,
    DROP CONSTRAINT IF EXISTS fk_role_orgs_org_tenant;
ALTER TABLE sys_menu_apis
    DROP CONSTRAINT IF EXISTS fk_menu_apis_menu_tenant,
    DROP CONSTRAINT IF EXISTS fk_menu_apis_api_tenant;
ALTER TABLE sys_role_menus
    DROP CONSTRAINT IF EXISTS fk_role_menus_role_tenant,
    DROP CONSTRAINT IF EXISTS fk_role_menus_menu_tenant;
ALTER TABLE sys_user_positions
    DROP CONSTRAINT IF EXISTS fk_user_positions_user_tenant,
    DROP CONSTRAINT IF EXISTS fk_user_positions_position_tenant;
ALTER TABLE sys_user_roles
    DROP CONSTRAINT IF EXISTS fk_user_roles_user_tenant,
    DROP CONSTRAINT IF EXISTS fk_user_roles_role_tenant;
ALTER TABLE sys_dict_items DROP CONSTRAINT IF EXISTS fk_dict_items_type_tenant;
ALTER TABLE sys_users DROP CONSTRAINT IF EXISTS fk_users_org_tenant;
ALTER TABLE sys_menus DROP CONSTRAINT IF EXISTS fk_menus_parent_tenant;
ALTER TABLE sys_orgs DROP CONSTRAINT IF EXISTS fk_orgs_parent_tenant;
DROP INDEX IF EXISTS uq_sessions_id_tenant;
DROP INDEX IF EXISTS uq_jobs_id_tenant;
DROP INDEX IF EXISTS uq_dict_types_id_tenant;
DROP INDEX IF EXISTS uq_apis_id_tenant;
DROP INDEX IF EXISTS uq_menus_id_tenant;
DROP INDEX IF EXISTS uq_positions_id_tenant;
DROP INDEX IF EXISTS uq_orgs_id_tenant;
DROP INDEX IF EXISTS uq_roles_id_tenant;
DROP INDEX IF EXISTS uq_users_id_tenant;
