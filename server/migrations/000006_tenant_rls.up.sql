DO $$
DECLARE
    table_name TEXT;
    tables TEXT[] := ARRAY[
        'sys_users', 'sys_orgs', 'sys_positions', 'sys_roles', 'sys_user_roles',
        'sys_user_positions', 'sys_menus', 'sys_apis', 'sys_menu_apis', 'sys_role_menus',
        'sys_role_orgs', 'sys_dict_types', 'sys_dict_items', 'sys_files', 'sys_jobs',
        'sys_job_runs', 'auth_sessions', 'auth_refresh_tokens', 'auth_factors',
        'auth_recovery_codes', 'auth_identities', 'sys_operation_logs', 'sys_login_logs',
        'sys_request_logs'
    ];
BEGIN
    FOREACH table_name IN ARRAY tables LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', table_name);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', table_name);
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON %I', table_name);
        EXECUTE format(
            'CREATE POLICY tenant_isolation ON %I USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::bigint) WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::bigint)',
            table_name
        );
    END LOOP;
END $$;
