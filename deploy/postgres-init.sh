#!/bin/sh
# 仅在全新实例/数据库初始化时运行；不会更新已有角色或迁移旧库。
set -eu
: "${POSTGRES_USER:?POSTGRES_USER is required}"
: "${POSTGRES_DB:?POSTGRES_DB is required}"
: "${MIGRATION_DB_PASSWORD:?MIGRATION_DB_PASSWORD is required}"
: "${APP_DB_PASSWORD:?APP_DB_PASSWORD is required}"

"${PSQL:-psql}" -X --no-password -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" <<'SQL'
\getenv migrator_pw MIGRATION_DB_PASSWORD
\getenv app_pw APP_DB_PASSWORD
BEGIN;
CREATE ROLE keel_migrator LOGIN PASSWORD :'migrator_pw' NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE keel_app LOGIN PASSWORD :'app_pw' NOSUPERUSER NOCREATEDB NOCREATEROLE;

SELECT format('ALTER DATABASE %I OWNER TO keel_migrator', current_database())
\gexec
SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', current_database())
\gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO keel_app', current_database())
\gexec
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO keel_app;

-- Keep migration state out of the app's business-table grants.
CREATE SCHEMA keel_migrations AUTHORIZATION keel_migrator;
ALTER DEFAULT PRIVILEGES FOR ROLE keel_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO keel_app;
ALTER DEFAULT PRIVILEGES FOR ROLE keel_migrator IN SCHEMA public
    GRANT USAGE ON SEQUENCES TO keel_app;
COMMIT;
SQL
