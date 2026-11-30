-- Data migration: irreversible by design. Navigation rows may predate this
-- migration (boot seed); deleting them would cascade to user-customized
-- sys_role_menus and sys_menu_apis grants.
SELECT 1;
