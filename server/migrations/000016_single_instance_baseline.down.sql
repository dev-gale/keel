-- Removes the baseline tables and their data. Only run on a disposable database.

BEGIN;

DROP TABLE outbox_events;
DROP TABLE sys_logs;
DROP TABLE auth_recovery_codes;
DROP TABLE auth_factors;
DROP TABLE auth_identities;
DROP TABLE auth_providers;
DROP TABLE auth_refresh_tokens;
DROP TABLE auth_sessions;
DROP TABLE sys_job_runs;
DROP TABLE sys_jobs;
DROP TABLE sys_files;
DROP TABLE sys_dict_items;
DROP TABLE sys_dict_types;
DROP TABLE sys_role_menus;
DROP TABLE sys_menu_apis;
DROP TABLE sys_apis;
DROP TABLE sys_menus;
DROP TABLE sys_role_orgs;
DROP TABLE sys_user_roles;
DROP TABLE sys_roles;
DROP TABLE sys_user_positions;
DROP TABLE sys_users;
DROP TABLE sys_positions;
DROP TABLE sys_orgs;

COMMIT;
