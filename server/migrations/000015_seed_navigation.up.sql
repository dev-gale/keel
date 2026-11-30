SET LOCAL row_security = off;
SELECT set_config('app.tenant_id', '1', true);

-- Run as a migration role that bypasses RLS. Source: internal/app/seed_data.go.
-- Include soft-deleted rows in the existence checks so they are not recreated.
INSERT INTO sys_apis (tenant_id, method, path, name, group_name, status)
SELECT 1, v.method, v.path, v.name, v.group_name, 'enabled'
FROM (VALUES
    ('POST', '/api/v1/auth/mfa/enroll/setup', '准备首登 MFA 绑定', '账户安全'),
    ('POST', '/api/v1/auth/mfa/enroll/confirm', '确认首登 MFA 绑定', '账户安全'),
    ('POST', '/api/v1/auth/account/mfa/confirm', '确认账户 MFA 绑定', '账户安全'),
    ('DELETE', '/api/v1/auth/oidc/:provider/link', '解绑外部身份', '账户安全'),

    ('GET', '/api/v1/users', '用户列表', '用户管理'),
    ('GET', '/api/v1/users/:id', '用户详情', '用户管理'),
    ('POST', '/api/v1/users', '创建用户', '用户管理'),
    ('PUT', '/api/v1/users/:id', '更新用户', '用户管理'),
    ('DELETE', '/api/v1/users/:id', '删除用户', '用户管理'),
    ('PUT', '/api/v1/users/:id/roles', '分配用户角色', '用户管理'),
    ('PUT', '/api/v1/users/:id/status', '更新用户状态', '用户管理'),
    ('POST', '/api/v1/users/:id/reset-password', '重置用户密码', '用户管理'),
    ('POST', '/api/v1/users/:id/revoke-sessions', '强制用户下线', '用户管理'),
    ('POST', '/api/v1/users/:id/mfa/reset', '重置用户MFA', '用户管理'),

    ('GET', '/api/v1/roles', '角色列表', '角色管理'),
    ('GET', '/api/v1/roles/options', '角色选项', '角色管理'),
    ('GET', '/api/v1/roles/:id', '角色详情', '角色管理'),
    ('POST', '/api/v1/roles', '创建角色', '角色管理'),
    ('PUT', '/api/v1/roles/:id', '更新角色', '角色管理'),
    ('PUT', '/api/v1/roles/:id/status', '启停角色', '角色管理'),
    ('DELETE', '/api/v1/roles/:id', '删除角色', '角色管理'),
    ('PUT', '/api/v1/roles/:id/menus', '分配角色菜单', '角色管理'),

    ('GET', '/api/v1/menus', '菜单列表', '菜单管理'),
    ('GET', '/api/v1/menus/:id', '菜单详情', '菜单管理'),
    ('POST', '/api/v1/menus', '创建菜单', '菜单管理'),
    ('PUT', '/api/v1/menus/:id', '更新菜单', '菜单管理'),
    ('DELETE', '/api/v1/menus/:id', '删除菜单', '菜单管理'),

    ('GET', '/api/v1/apis', 'API列表', 'API管理'),
    ('GET', '/api/v1/apis/options', 'API选项', 'API管理'),
    ('POST', '/api/v1/apis', '创建API', 'API管理'),
    ('PUT', '/api/v1/apis/:id', '更新API', 'API管理'),
    ('DELETE', '/api/v1/apis/:id', '删除API', 'API管理'),

    ('GET', '/api/v1/orgs', '组织列表', '组织架构'),
    ('POST', '/api/v1/orgs', '创建组织', '组织架构'),
    ('PUT', '/api/v1/orgs/:id', '更新组织', '组织架构'),
    ('DELETE', '/api/v1/orgs/:id', '删除组织', '组织架构'),

    ('GET', '/api/v1/positions', '职位列表', '职位管理'),
    ('GET', '/api/v1/positions/options', '职位选项', '职位管理'),
    ('POST', '/api/v1/positions', '创建职位', '职位管理'),
    ('PUT', '/api/v1/positions/:id', '更新职位', '职位管理'),
    ('DELETE', '/api/v1/positions/:id', '删除职位', '职位管理'),

    ('GET', '/api/v1/tenant-packages', '租户套餐列表', '租户套餐'),
    ('POST', '/api/v1/tenant-packages', '创建租户套餐', '租户套餐'),
    ('PUT', '/api/v1/tenant-packages/:id', '更新租户套餐', '租户套餐'),
    ('GET', '/api/v1/tenants', '租户列表', '租户列表'),
    ('POST', '/api/v1/tenants', '开通租户', '租户列表'),
    ('PUT', '/api/v1/tenants/:id', '更新租户', '租户列表'),

    ('GET', '/api/v1/logs', '日志查询', '日志记录'),

    ('GET', '/api/v1/dict-types', '字典类型列表', '字典管理'),
    ('POST', '/api/v1/dict-types', '创建字典类型', '字典管理'),
    ('PUT', '/api/v1/dict-types/:id', '更新字典类型', '字典管理'),
    ('DELETE', '/api/v1/dict-types/:id', '删除字典类型', '字典管理'),
    ('GET', '/api/v1/dict-items', '字典项列表', '字典管理'),
    ('POST', '/api/v1/dict-items', '创建字典项', '字典管理'),
    ('PUT', '/api/v1/dict-items/:id', '更新字典项', '字典管理'),
    ('DELETE', '/api/v1/dict-items/:id', '删除字典项', '字典管理'),
    ('GET', '/api/v1/dicts/:code', '按编码读取字典', '字典管理'),

    ('GET', '/api/v1/files', '文件列表', '文件管理'),
    ('POST', '/api/v1/files', '上传文件', '文件管理'),
    ('POST', '/api/v1/files/:id/download-ticket', '签发下载票据', '文件管理'),
    ('POST', '/api/v1/files/:id/rescan', '重新扫描文件', '文件管理'),
    ('POST', '/api/v1/files/rescan-all', '批量复检文件', '文件管理'),
    ('DELETE', '/api/v1/files/:id', '删除文件', '文件管理'),

    ('GET', '/api/v1/jobs', '任务列表', '定时任务'),
    ('POST', '/api/v1/jobs', '创建任务', '定时任务'),
    ('PUT', '/api/v1/jobs/:id', '更新任务', '定时任务'),
    ('DELETE', '/api/v1/jobs/:id', '删除任务', '定时任务'),
    ('PUT', '/api/v1/jobs/:id/status', '启停任务', '定时任务'),
    ('POST', '/api/v1/jobs/:id/trigger', '手动执行任务', '定时任务'),
    ('GET', '/api/v1/jobs/:id/runs', '任务运行记录', '定时任务'),
    ('GET', '/api/v1/job-runs/:id', '任务运行详情', '定时任务'),

    ('GET', '/api/v1/skills', '技能列表', 'AI 集成'),
    ('GET', '/api/v1/skills/:name', '技能详情', 'AI 集成')
) AS v(method, path, name, group_name)
WHERE NOT EXISTS (
    SELECT 1 FROM sys_apis a WHERE a.tenant_id = 1 AND a.method = v.method AND a.path = v.path
);

-- Depth 0: root menus.
INSERT INTO sys_menus (tenant_id, parent_id, type, code, name, path, component, perm_code, icon, sort, visible, status)
SELECT 1, NULL, v.type, v.code, v.name, v.path, v.component, v.perm_code, v.icon, v.sort, v.type <> 'button', 'enabled'
FROM (VALUES
    ('menu', 'dashboard', '工作台', '/dashboard', 'Dashboard', '', 'DashboardOutlined', 1),
    ('directory', 'system', '系统管理', '/system', '', '', 'SettingOutlined', 10),
    ('directory', 'infrastructure', '基础设施', '/infrastructure', '', '', 'ToolOutlined', 20),
    ('directory', 'ai_integration', 'AI 集成', '/ai', '', '', 'RobotOutlined', 30)
) AS v(type, code, name, path, component, perm_code, icon, sort)
WHERE NOT EXISTS (
    SELECT 1 FROM sys_menus m WHERE m.tenant_id = 1 AND m.code = v.code
);

-- Depth 1: children of root menus.
INSERT INTO sys_menus (tenant_id, parent_id, type, code, name, path, component, perm_code, icon, sort, visible, status)
SELECT 1, (SELECT p.id FROM sys_menus p WHERE p.tenant_id = 1 AND p.code = v.parent_code AND p.deleted_at IS NULL),
       v.type, v.code, v.name, v.path, v.component, v.perm_code, v.icon, v.sort, v.type <> 'button', 'enabled'
FROM (VALUES
    ('system', 'menu', 'system_user', '用户管理', '/system/users', 'System/User', '', 'UserOutlined', 1),
    ('system', 'menu', 'system_role', '角色管理', '/system/roles', 'System/Role', '', 'TeamOutlined', 2),
    ('system', 'menu', 'system_menu', '菜单管理', '/system/menus', 'System/Menu', '', 'MenuOutlined', 3),
    ('system', 'menu', 'system_api', 'API 管理', '/system/apis', 'System/Api', '', 'ApiOutlined', 4),
    ('system', 'menu', 'system_org', '组织架构', '/system/orgs', 'System/Org', '', 'ApartmentOutlined', 5),
    ('system', 'menu', 'system_position', '职位管理', '/system/positions', 'System/Position', '', 'IdcardOutlined', 6),
    ('system', 'menu', 'system_log', '日志查询', '/system/logs', 'System/Log', '', 'FileTextOutlined', 7),

    ('infrastructure', 'menu', 'infra_dictionary', '字典管理', '/infrastructure/dictionaries', 'Infrastructure/Dictionary', '', 'BookOutlined', 1),
    ('infrastructure', 'menu', 'infra_file', '文件管理', '/infrastructure/files', 'Infrastructure/File', '', 'FolderOpenOutlined', 2),
    ('infrastructure', 'menu', 'infra_job', '定时任务', '/infrastructure/jobs', 'Infrastructure/Job', '', 'FieldTimeOutlined', 3),

    ('ai_integration', 'menu', 'ai_llms_txt', 'LLMs.txt', '/ai/llms-txt', 'AI/LLMsTxt', '', 'FileTextOutlined', 1),
    ('ai_integration', 'menu', 'ai_skills', 'Agent Skills', '/ai/skills', 'AI/Skills', '', 'BookOutlined', 2),
    ('ai_integration', 'menu', 'ai_mcp', 'MCP Server', '/ai/mcp', 'AI/MCP', '', 'ApiOutlined', 3)
) AS v(parent_code, type, code, name, path, component, perm_code, icon, sort)
WHERE NOT EXISTS (
    SELECT 1 FROM sys_menus m WHERE m.tenant_id = 1 AND m.code = v.code
) AND EXISTS (
    SELECT 1 FROM sys_menus p WHERE p.tenant_id = 1 AND p.code = v.parent_code AND p.deleted_at IS NULL
);

-- Depth 2: button permissions.
INSERT INTO sys_menus (tenant_id, parent_id, type, code, name, path, component, perm_code, icon, sort, visible, status)
SELECT 1, (SELECT p.id FROM sys_menus p WHERE p.tenant_id = 1 AND p.code = v.parent_code AND p.deleted_at IS NULL),
       v.type, v.code, v.name, v.path, v.component, v.perm_code, v.icon, v.sort, v.type <> 'button', 'enabled'
FROM (VALUES
    ('system_user', 'button', 'system_user_create', '新建用户', '', '', 'system:user:create', '', 1),
    ('system_user', 'button', 'system_user_update', '编辑用户', '', '', 'system:user:update', '', 2),
    ('system_user', 'button', 'system_user_delete', '删除用户', '', '', 'system:user:delete', '', 3),
    ('system_user', 'button', 'system_user_assign', '用户安全操作', '', '', 'system:user:assign', '', 4),

    ('system_role', 'button', 'system_role_create', '新建角色', '', '', 'system:role:create', '', 1),
    ('system_role', 'button', 'system_role_update', '编辑角色', '', '', 'system:role:update', '', 2),
    ('system_role', 'button', 'system_role_delete', '删除角色', '', '', 'system:role:delete', '', 3),
    ('system_role', 'button', 'system_role_menus', '菜单授权', '', '', 'system:role:menus', '', 4),

    ('system_menu', 'button', 'system_menu_create', '新建菜单', '', '', 'system:menu:create', '', 1),
    ('system_menu', 'button', 'system_menu_update', '编辑菜单', '', '', 'system:menu:update', '', 2),
    ('system_menu', 'button', 'system_menu_delete', '删除菜单', '', '', 'system:menu:delete', '', 3),

    ('system_api', 'button', 'system_api_create', '新建 API', '', '', 'system:api:create', '', 1),
    ('system_api', 'button', 'system_api_update', '编辑 API', '', '', 'system:api:update', '', 2),
    ('system_api', 'button', 'system_api_delete', '删除 API', '', '', 'system:api:delete', '', 3),

    ('system_org', 'button', 'system_org_create', '新建组织', '', '', 'system:org:create', '', 1),
    ('system_org', 'button', 'system_org_update', '编辑组织', '', '', 'system:org:update', '', 2),
    ('system_org', 'button', 'system_org_delete', '删除组织', '', '', 'system:org:delete', '', 3),

    ('system_position', 'button', 'system_position_create', '新建职位', '', '', 'system:position:create', '', 1),
    ('system_position', 'button', 'system_position_update', '编辑职位', '', '', 'system:position:update', '', 2),
    ('system_position', 'button', 'system_position_delete', '删除职位', '', '', 'system:position:delete', '', 3),

    ('infra_dictionary', 'button', 'infra_dictionary_type_create', '新建字典类型', '', '', 'infrastructure:dict:type:create', '', 1),
    ('infra_dictionary', 'button', 'infra_dictionary_type_update', '编辑字典类型', '', '', 'infrastructure:dict:type:update', '', 2),
    ('infra_dictionary', 'button', 'infra_dictionary_type_delete', '删除字典类型', '', '', 'infrastructure:dict:type:delete', '', 3),
    ('infra_dictionary', 'button', 'infra_dictionary_item_create', '新建字典项', '', '', 'infrastructure:dict:item:create', '', 4),
    ('infra_dictionary', 'button', 'infra_dictionary_item_update', '编辑字典项', '', '', 'infrastructure:dict:item:update', '', 5),
    ('infra_dictionary', 'button', 'infra_dictionary_item_delete', '删除字典项', '', '', 'infrastructure:dict:item:delete', '', 6),

    ('infra_file', 'button', 'infra_file_upload', '上传文件', '', '', 'infrastructure:file:upload', '', 1),
    ('infra_file', 'button', 'infra_file_scan', '重新扫描文件', '', '', 'infrastructure:file:scan', '', 2),
    ('infra_file', 'button', 'infra_file_delete', '删除文件', '', '', 'infrastructure:file:delete', '', 3),

    ('infra_job', 'button', 'infra_job_create', '新建任务', '', '', 'infrastructure:job:create', '', 1),
    ('infra_job', 'button', 'infra_job_update', '编辑任务', '', '', 'infrastructure:job:update', '', 2),
    ('infra_job', 'button', 'infra_job_delete', '删除任务', '', '', 'infrastructure:job:delete', '', 3),
    ('infra_job', 'button', 'infra_job_status', '启停任务', '', '', 'infrastructure:job:status', '', 4),
    ('infra_job', 'button', 'infra_job_trigger', '执行任务', '', '', 'infrastructure:job:trigger', '', 5)
) AS v(parent_code, type, code, name, path, component, perm_code, icon, sort)
WHERE NOT EXISTS (
    SELECT 1 FROM sys_menus m WHERE m.tenant_id = 1 AND m.code = v.code
) AND EXISTS (
    SELECT 1 FROM sys_menus p WHERE p.tenant_id = 1 AND p.code = v.parent_code AND p.deleted_at IS NULL
);

INSERT INTO sys_menu_apis (tenant_id, menu_id, api_id)
SELECT 1, m.id, a.id
FROM (VALUES
    ('system_user', 'GET', '/api/v1/users'),
    ('system_user', 'GET', '/api/v1/users/:id'),
    ('system_user_create', 'POST', '/api/v1/users'),
    ('system_user_create', 'GET', '/api/v1/roles/options'),
    ('system_user_create', 'GET', '/api/v1/positions/options'),
    ('system_user_update', 'PUT', '/api/v1/users/:id'),
    ('system_user_update', 'GET', '/api/v1/roles/options'),
    ('system_user_update', 'GET', '/api/v1/positions/options'),
    ('system_user_delete', 'DELETE', '/api/v1/users/:id'),
    ('system_user_assign', 'PUT', '/api/v1/users/:id/roles'),
    ('system_user_assign', 'PUT', '/api/v1/users/:id/status'),
    ('system_user_assign', 'POST', '/api/v1/users/:id/reset-password'),
    ('system_user_assign', 'POST', '/api/v1/users/:id/revoke-sessions'),
    ('system_user_assign', 'POST', '/api/v1/users/:id/mfa/reset'),
    ('system_user_assign', 'GET', '/api/v1/roles/options'),

    ('system_role', 'GET', '/api/v1/roles'),
    ('system_role', 'GET', '/api/v1/roles/:id'),
    ('system_role', 'GET', '/api/v1/roles/options'),
    ('system_role_create', 'POST', '/api/v1/roles'),
    ('system_role_update', 'PUT', '/api/v1/roles/:id'),
    ('system_role_update', 'PUT', '/api/v1/roles/:id/status'),
    ('system_role_delete', 'DELETE', '/api/v1/roles/:id'),
    ('system_role_menus', 'PUT', '/api/v1/roles/:id/menus'),
    ('system_role_menus', 'GET', '/api/v1/apis/options'),

    ('system_menu', 'GET', '/api/v1/menus'),
    ('system_menu', 'GET', '/api/v1/menus/:id'),
    ('system_menu_create', 'POST', '/api/v1/menus'),
    ('system_menu_create', 'GET', '/api/v1/apis/options'),
    ('system_menu_update', 'PUT', '/api/v1/menus/:id'),
    ('system_menu_update', 'GET', '/api/v1/apis/options'),
    ('system_menu_delete', 'DELETE', '/api/v1/menus/:id'),

    ('system_api', 'GET', '/api/v1/apis'),
    ('system_api', 'GET', '/api/v1/apis/options'),
    ('system_api_create', 'POST', '/api/v1/apis'),
    ('system_api_update', 'PUT', '/api/v1/apis/:id'),
    ('system_api_delete', 'DELETE', '/api/v1/apis/:id'),

    ('system_org', 'GET', '/api/v1/orgs'),
    ('system_org_create', 'POST', '/api/v1/orgs'),
    ('system_org_update', 'PUT', '/api/v1/orgs/:id'),
    ('system_org_delete', 'DELETE', '/api/v1/orgs/:id'),

    ('system_position', 'GET', '/api/v1/positions'),
    ('system_position', 'GET', '/api/v1/positions/options'),
    ('system_position_create', 'POST', '/api/v1/positions'),
    ('system_position_update', 'PUT', '/api/v1/positions/:id'),
    ('system_position_delete', 'DELETE', '/api/v1/positions/:id'),

    ('system_log', 'GET', '/api/v1/logs'),

    ('infra_dictionary', 'GET', '/api/v1/dict-types'),
    ('infra_dictionary', 'GET', '/api/v1/dict-items'),
    ('infra_dictionary', 'GET', '/api/v1/dicts/:code'),
    ('infra_dictionary_type_create', 'POST', '/api/v1/dict-types'),
    ('infra_dictionary_type_update', 'PUT', '/api/v1/dict-types/:id'),
    ('infra_dictionary_type_delete', 'DELETE', '/api/v1/dict-types/:id'),
    ('infra_dictionary_item_create', 'POST', '/api/v1/dict-items'),
    ('infra_dictionary_item_update', 'PUT', '/api/v1/dict-items/:id'),
    ('infra_dictionary_item_delete', 'DELETE', '/api/v1/dict-items/:id'),

    ('infra_file', 'GET', '/api/v1/files'),
    ('infra_file', 'POST', '/api/v1/files/:id/download-ticket'),
    ('infra_file_upload', 'POST', '/api/v1/files'),
    ('infra_file_scan', 'POST', '/api/v1/files/:id/rescan'),
    ('infra_file_scan', 'POST', '/api/v1/files/rescan-all'),
    ('infra_file_delete', 'DELETE', '/api/v1/files/:id'),

    ('infra_job', 'GET', '/api/v1/jobs'),
    ('infra_job', 'GET', '/api/v1/jobs/:id/runs'),
    ('infra_job', 'GET', '/api/v1/job-runs/:id'),
    ('infra_job_create', 'POST', '/api/v1/jobs'),
    ('infra_job_update', 'PUT', '/api/v1/jobs/:id'),
    ('infra_job_delete', 'DELETE', '/api/v1/jobs/:id'),
    ('infra_job_status', 'PUT', '/api/v1/jobs/:id/status'),
    ('infra_job_trigger', 'POST', '/api/v1/jobs/:id/trigger'),

    ('ai_skills', 'GET', '/api/v1/skills'),
    ('ai_skills', 'GET', '/api/v1/skills/:name')
) AS v(menu_code, method, path)
JOIN sys_menus m ON m.tenant_id = 1 AND m.code = v.menu_code AND m.deleted_at IS NULL
JOIN sys_apis a ON a.tenant_id = 1 AND a.method = v.method AND a.path = v.path AND a.deleted_at IS NULL
ON CONFLICT (tenant_id, menu_id, api_id) DO NOTHING;

-- Backfill icons only where they are empty, so existing installs (whose rows
-- were created by the old Go seed without AI icons) get them too. Never
-- overwrite a non-empty icon chosen by an operator.
UPDATE sys_menus m SET icon = v.icon, updated_at = now()
FROM (VALUES
    ('ai_llms_txt', 'FileTextOutlined'),
    ('ai_skills', 'BookOutlined'),
    ('ai_mcp', 'ApiOutlined')
) AS v(code, icon)
WHERE m.tenant_id = 1 AND m.code = v.code
  AND m.deleted_at IS NULL
  AND (m.icon IS NULL OR btrim(m.icon) = '');

-- Require each eligible menu by code, including soft-deleted rows. A child
-- intentionally skipped because its parent is missing or deleted is not an error.
DO $$
DECLARE
    missing_codes text;
BEGIN
    SELECT string_agg(expected.code, ', ' ORDER BY expected.code) INTO missing_codes
    FROM (VALUES
        (NULL, ARRAY['dashboard', 'system', 'infrastructure', 'ai_integration']),
        ('system', ARRAY['system_user', 'system_role', 'system_menu', 'system_api', 'system_org', 'system_position', 'system_log']),
        ('infrastructure', ARRAY['infra_dictionary', 'infra_file', 'infra_job']),
        ('ai_integration', ARRAY['ai_llms_txt', 'ai_skills', 'ai_mcp']),
        ('system_user', ARRAY['system_user_create', 'system_user_update', 'system_user_delete', 'system_user_assign']),
        ('system_role', ARRAY['system_role_create', 'system_role_update', 'system_role_delete', 'system_role_menus']),
        ('system_menu', ARRAY['system_menu_create', 'system_menu_update', 'system_menu_delete']),
        ('system_api', ARRAY['system_api_create', 'system_api_update', 'system_api_delete']),
        ('system_org', ARRAY['system_org_create', 'system_org_update', 'system_org_delete']),
        ('system_position', ARRAY['system_position_create', 'system_position_update', 'system_position_delete']),
        ('infra_dictionary', ARRAY['infra_dictionary_type_create', 'infra_dictionary_type_update', 'infra_dictionary_type_delete',
                                   'infra_dictionary_item_create', 'infra_dictionary_item_update', 'infra_dictionary_item_delete']),
        ('infra_file', ARRAY['infra_file_upload', 'infra_file_scan', 'infra_file_delete']),
        ('infra_job', ARRAY['infra_job_create', 'infra_job_update', 'infra_job_delete', 'infra_job_status', 'infra_job_trigger'])
    ) AS v(parent_code, codes)
    CROSS JOIN LATERAL unnest(v.codes) AS expected(code)
    WHERE (v.parent_code IS NULL OR EXISTS (
        SELECT 1 FROM sys_menus p WHERE p.tenant_id = 1 AND p.code = v.parent_code AND p.deleted_at IS NULL
    )) AND NOT EXISTS (
        SELECT 1 FROM sys_menus m WHERE m.tenant_id = 1 AND m.code = expected.code
    );

    IF missing_codes IS NOT NULL THEN
        RAISE EXCEPTION 'navigation seed incomplete: missing menus %', missing_codes;
    END IF;
END $$;
