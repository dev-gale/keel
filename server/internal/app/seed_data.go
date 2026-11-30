package app

var apiSeeds = []apiSeed{
	{Key: "mfa_enroll_setup", Method: "POST", Path: "/api/v1/auth/mfa/enroll/setup", Name: "准备首登 MFA 绑定", GroupName: "账户安全"},
	{Key: "mfa_enroll_confirm", Method: "POST", Path: "/api/v1/auth/mfa/enroll/confirm", Name: "确认首登 MFA 绑定", GroupName: "账户安全"},
	{Key: "account_mfa_confirm", Method: "POST", Path: "/api/v1/auth/account/mfa/confirm", Name: "确认账户 MFA 绑定", GroupName: "账户安全"},
	{Key: "oidc_identity_unlink", Method: "DELETE", Path: "/api/v1/auth/oidc/:provider/link", Name: "解绑外部身份", GroupName: "账户安全"},

	{Key: "user_list", Method: "GET", Path: "/api/v1/users", Name: "用户列表", GroupName: "用户管理"},
	{Key: "user_detail", Method: "GET", Path: "/api/v1/users/:id", Name: "用户详情", GroupName: "用户管理"},
	{Key: "user_create", Method: "POST", Path: "/api/v1/users", Name: "创建用户", GroupName: "用户管理"},
	{Key: "user_update", Method: "PUT", Path: "/api/v1/users/:id", Name: "更新用户", GroupName: "用户管理"},
	{Key: "user_delete", Method: "DELETE", Path: "/api/v1/users/:id", Name: "删除用户", GroupName: "用户管理"},
	{Key: "user_roles", Method: "PUT", Path: "/api/v1/users/:id/roles", Name: "分配用户角色", GroupName: "用户管理"},
	{Key: "user_status", Method: "PUT", Path: "/api/v1/users/:id/status", Name: "更新用户状态", GroupName: "用户管理"},
	{Key: "user_reset", Method: "POST", Path: "/api/v1/users/:id/reset-password", Name: "重置用户密码", GroupName: "用户管理"},
	{Key: "user_revoke", Method: "POST", Path: "/api/v1/users/:id/revoke-sessions", Name: "强制用户下线", GroupName: "用户管理"},
	{Key: "user_mfa_reset", Method: "POST", Path: "/api/v1/users/:id/mfa/reset", Name: "重置用户MFA", GroupName: "用户管理"},

	{Key: "role_list", Method: "GET", Path: "/api/v1/roles", Name: "角色列表", GroupName: "角色管理"},
	{Key: "role_options", Method: "GET", Path: "/api/v1/roles/options", Name: "角色选项", GroupName: "角色管理"},
	{Key: "role_detail", Method: "GET", Path: "/api/v1/roles/:id", Name: "角色详情", GroupName: "角色管理"},
	{Key: "role_create", Method: "POST", Path: "/api/v1/roles", Name: "创建角色", GroupName: "角色管理"},
	{Key: "role_update", Method: "PUT", Path: "/api/v1/roles/:id", Name: "更新角色", GroupName: "角色管理"},
	{Key: "role_status", Method: "PUT", Path: "/api/v1/roles/:id/status", Name: "启停角色", GroupName: "角色管理"},
	{Key: "role_delete", Method: "DELETE", Path: "/api/v1/roles/:id", Name: "删除角色", GroupName: "角色管理"},
	{Key: "role_menus", Method: "PUT", Path: "/api/v1/roles/:id/menus", Name: "分配角色菜单", GroupName: "角色管理"},

	{Key: "menu_list", Method: "GET", Path: "/api/v1/menus", Name: "菜单列表", GroupName: "菜单管理"},
	{Key: "menu_detail", Method: "GET", Path: "/api/v1/menus/:id", Name: "菜单详情", GroupName: "菜单管理"},
	{Key: "menu_create", Method: "POST", Path: "/api/v1/menus", Name: "创建菜单", GroupName: "菜单管理"},
	{Key: "menu_update", Method: "PUT", Path: "/api/v1/menus/:id", Name: "更新菜单", GroupName: "菜单管理"},
	{Key: "menu_delete", Method: "DELETE", Path: "/api/v1/menus/:id", Name: "删除菜单", GroupName: "菜单管理"},

	{Key: "api_list", Method: "GET", Path: "/api/v1/apis", Name: "API列表", GroupName: "API管理"},
	{Key: "api_options", Method: "GET", Path: "/api/v1/apis/options", Name: "API选项", GroupName: "API管理"},
	{Key: "api_create", Method: "POST", Path: "/api/v1/apis", Name: "创建API", GroupName: "API管理"},
	{Key: "api_update", Method: "PUT", Path: "/api/v1/apis/:id", Name: "更新API", GroupName: "API管理"},
	{Key: "api_delete", Method: "DELETE", Path: "/api/v1/apis/:id", Name: "删除API", GroupName: "API管理"},

	{Key: "org_list", Method: "GET", Path: "/api/v1/orgs", Name: "组织列表", GroupName: "组织架构"},
	{Key: "org_create", Method: "POST", Path: "/api/v1/orgs", Name: "创建组织", GroupName: "组织架构"},
	{Key: "org_update", Method: "PUT", Path: "/api/v1/orgs/:id", Name: "更新组织", GroupName: "组织架构"},
	{Key: "org_delete", Method: "DELETE", Path: "/api/v1/orgs/:id", Name: "删除组织", GroupName: "组织架构"},

	{Key: "pos_list", Method: "GET", Path: "/api/v1/positions", Name: "职位列表", GroupName: "职位管理"},
	{Key: "pos_options", Method: "GET", Path: "/api/v1/positions/options", Name: "职位选项", GroupName: "职位管理"},
	{Key: "pos_create", Method: "POST", Path: "/api/v1/positions", Name: "创建职位", GroupName: "职位管理"},
	{Key: "pos_update", Method: "PUT", Path: "/api/v1/positions/:id", Name: "更新职位", GroupName: "职位管理"},
	{Key: "pos_delete", Method: "DELETE", Path: "/api/v1/positions/:id", Name: "删除职位", GroupName: "职位管理"},

	{Key: "tenant_pkg_list", Method: "GET", Path: "/api/v1/tenant-packages", Name: "租户套餐列表", GroupName: "租户套餐"},
	{Key: "tenant_pkg_create", Method: "POST", Path: "/api/v1/tenant-packages", Name: "创建租户套餐", GroupName: "租户套餐"},
	{Key: "tenant_pkg_update", Method: "PUT", Path: "/api/v1/tenant-packages/:id", Name: "更新租户套餐", GroupName: "租户套餐"},
	{Key: "tenant_list", Method: "GET", Path: "/api/v1/tenants", Name: "租户列表", GroupName: "租户列表"},
	{Key: "tenant_create", Method: "POST", Path: "/api/v1/tenants", Name: "开通租户", GroupName: "租户列表"},
	{Key: "tenant_update", Method: "PUT", Path: "/api/v1/tenants/:id", Name: "更新租户", GroupName: "租户列表"},

	{Key: "log_list", Method: "GET", Path: "/api/v1/logs", Name: "日志查询", GroupName: "日志记录"},

	{Key: "dict_type_list", Method: "GET", Path: "/api/v1/dict-types", Name: "字典类型列表", GroupName: "字典管理"},
	{Key: "dict_type_create", Method: "POST", Path: "/api/v1/dict-types", Name: "创建字典类型", GroupName: "字典管理"},
	{Key: "dict_type_update", Method: "PUT", Path: "/api/v1/dict-types/:id", Name: "更新字典类型", GroupName: "字典管理"},
	{Key: "dict_type_delete", Method: "DELETE", Path: "/api/v1/dict-types/:id", Name: "删除字典类型", GroupName: "字典管理"},
	{Key: "dict_item_list", Method: "GET", Path: "/api/v1/dict-items", Name: "字典项列表", GroupName: "字典管理"},
	{Key: "dict_item_create", Method: "POST", Path: "/api/v1/dict-items", Name: "创建字典项", GroupName: "字典管理"},
	{Key: "dict_item_update", Method: "PUT", Path: "/api/v1/dict-items/:id", Name: "更新字典项", GroupName: "字典管理"},
	{Key: "dict_item_delete", Method: "DELETE", Path: "/api/v1/dict-items/:id", Name: "删除字典项", GroupName: "字典管理"},
	{Key: "dict_get", Method: "GET", Path: "/api/v1/dicts/:code", Name: "按编码读取字典", GroupName: "字典管理"},

	{Key: "file_list", Method: "GET", Path: "/api/v1/files", Name: "文件列表", GroupName: "文件管理"},
	{Key: "file_upload", Method: "POST", Path: "/api/v1/files", Name: "上传文件", GroupName: "文件管理"},
	{Key: "file_download_ticket", Method: "POST", Path: "/api/v1/files/:id/download-ticket", Name: "签发下载票据", GroupName: "文件管理"},
	{Key: "file_rescan", Method: "POST", Path: "/api/v1/files/:id/rescan", Name: "重新扫描文件", GroupName: "文件管理"},
	{Key: "file_rescan_all", Method: "POST", Path: "/api/v1/files/rescan-all", Name: "批量复检文件", GroupName: "文件管理"},
	{Key: "file_delete", Method: "DELETE", Path: "/api/v1/files/:id", Name: "删除文件", GroupName: "文件管理"},

	{Key: "job_list", Method: "GET", Path: "/api/v1/jobs", Name: "任务列表", GroupName: "定时任务"},
	{Key: "job_create", Method: "POST", Path: "/api/v1/jobs", Name: "创建任务", GroupName: "定时任务"},
	{Key: "job_update", Method: "PUT", Path: "/api/v1/jobs/:id", Name: "更新任务", GroupName: "定时任务"},
	{Key: "job_delete", Method: "DELETE", Path: "/api/v1/jobs/:id", Name: "删除任务", GroupName: "定时任务"},
	{Key: "job_status", Method: "PUT", Path: "/api/v1/jobs/:id/status", Name: "启停任务", GroupName: "定时任务"},
	{Key: "job_trigger", Method: "POST", Path: "/api/v1/jobs/:id/trigger", Name: "手动执行任务", GroupName: "定时任务"},
	{Key: "job_runs", Method: "GET", Path: "/api/v1/jobs/:id/runs", Name: "任务运行记录", GroupName: "定时任务"},
	{Key: "job_run_detail", Method: "GET", Path: "/api/v1/job-runs/:id", Name: "任务运行详情", GroupName: "定时任务"},

	{Key: "skills_list", Method: "GET", Path: "/api/v1/skills", Name: "技能列表", GroupName: "AI 集成"},
	{Key: "skills_get", Method: "GET", Path: "/api/v1/skills/:name", Name: "技能详情", GroupName: "AI 集成"},
}

var menuSeeds = []menuSeed{
	{Code: "dashboard", Type: "menu", Name: "工作台", Path: "/dashboard", Component: "Dashboard", Icon: "DashboardOutlined", Sort: 1},
	{Code: "system", Type: "directory", Name: "系统管理", Path: "/system", Icon: "SettingOutlined", Sort: 10, Children: []menuSeed{
		{Code: "system_user", Type: "menu", Name: "用户管理", Path: "/system/users", Component: "System/User", Icon: "UserOutlined", Sort: 1, APIKeys: []string{"user_list", "user_detail"}, Children: []menuSeed{
			{Code: "system_user_create", Type: "button", Name: "新建用户", PermCode: "system:user:create", Sort: 1, APIKeys: []string{"user_create", "role_options", "pos_options"}},
			{Code: "system_user_update", Type: "button", Name: "编辑用户", PermCode: "system:user:update", Sort: 2, APIKeys: []string{"user_update", "role_options", "pos_options"}},
			{Code: "system_user_delete", Type: "button", Name: "删除用户", PermCode: "system:user:delete", Sort: 3, APIKeys: []string{"user_delete"}},
			{Code: "system_user_assign", Type: "button", Name: "用户安全操作", PermCode: "system:user:assign", Sort: 4, APIKeys: []string{"user_roles", "user_status", "user_reset", "user_revoke", "user_mfa_reset", "role_options"}},
		}},
		{Code: "system_role", Type: "menu", Name: "角色管理", Path: "/system/roles", Component: "System/Role", Icon: "TeamOutlined", Sort: 2, APIKeys: []string{"role_list", "role_detail", "role_options"}, Children: []menuSeed{
			{Code: "system_role_create", Type: "button", Name: "新建角色", PermCode: "system:role:create", Sort: 1, APIKeys: []string{"role_create"}},
			{Code: "system_role_update", Type: "button", Name: "编辑角色", PermCode: "system:role:update", Sort: 2, APIKeys: []string{"role_update", "role_status"}},
			{Code: "system_role_delete", Type: "button", Name: "删除角色", PermCode: "system:role:delete", Sort: 3, APIKeys: []string{"role_delete"}},
			{Code: "system_role_menus", Type: "button", Name: "菜单授权", PermCode: "system:role:menus", Sort: 4, APIKeys: []string{"role_menus", "api_options"}},
		}},
		{Code: "system_menu", Type: "menu", Name: "菜单管理", Path: "/system/menus", Component: "System/Menu", Icon: "MenuOutlined", Sort: 3, APIKeys: []string{"menu_list", "menu_detail"}, Children: []menuSeed{
			{Code: "system_menu_create", Type: "button", Name: "新建菜单", PermCode: "system:menu:create", Sort: 1, APIKeys: []string{"menu_create", "api_options"}},
			{Code: "system_menu_update", Type: "button", Name: "编辑菜单", PermCode: "system:menu:update", Sort: 2, APIKeys: []string{"menu_update", "api_options"}},
			{Code: "system_menu_delete", Type: "button", Name: "删除菜单", PermCode: "system:menu:delete", Sort: 3, APIKeys: []string{"menu_delete"}},
		}},
		{Code: "system_api", Type: "menu", Name: "API 管理", Path: "/system/apis", Component: "System/Api", Icon: "ApiOutlined", Sort: 4, APIKeys: []string{"api_list", "api_options"}, Children: []menuSeed{
			{Code: "system_api_create", Type: "button", Name: "新建 API", PermCode: "system:api:create", Sort: 1, APIKeys: []string{"api_create"}},
			{Code: "system_api_update", Type: "button", Name: "编辑 API", PermCode: "system:api:update", Sort: 2, APIKeys: []string{"api_update"}},
			{Code: "system_api_delete", Type: "button", Name: "删除 API", PermCode: "system:api:delete", Sort: 3, APIKeys: []string{"api_delete"}},
		}},
		{Code: "system_org", Type: "menu", Name: "组织架构", Path: "/system/orgs", Component: "System/Org", Icon: "ApartmentOutlined", Sort: 5, APIKeys: []string{"org_list"}, Children: []menuSeed{
			{Code: "system_org_create", Type: "button", Name: "新建组织", PermCode: "system:org:create", Sort: 1, APIKeys: []string{"org_create"}},
			{Code: "system_org_update", Type: "button", Name: "编辑组织", PermCode: "system:org:update", Sort: 2, APIKeys: []string{"org_update"}},
			{Code: "system_org_delete", Type: "button", Name: "删除组织", PermCode: "system:org:delete", Sort: 3, APIKeys: []string{"org_delete"}},
		}},
		{Code: "system_position", Type: "menu", Name: "职位管理", Path: "/system/positions", Component: "System/Position", Icon: "IdcardOutlined", Sort: 6, APIKeys: []string{"pos_list", "pos_options"}, Children: []menuSeed{
			{Code: "system_position_create", Type: "button", Name: "新建职位", PermCode: "system:position:create", Sort: 1, APIKeys: []string{"pos_create"}},
			{Code: "system_position_update", Type: "button", Name: "编辑职位", PermCode: "system:position:update", Sort: 2, APIKeys: []string{"pos_update"}},
			{Code: "system_position_delete", Type: "button", Name: "删除职位", PermCode: "system:position:delete", Sort: 3, APIKeys: []string{"pos_delete"}},
		}},
		{Code: "system_log", Type: "menu", Name: "日志查询", Path: "/system/logs", Component: "System/Log", Icon: "FileTextOutlined", Sort: 7, APIKeys: []string{"log_list"}},
	}},
	{Code: "infrastructure", Type: "directory", Name: "基础设施", Path: "/infrastructure", Icon: "ToolOutlined", Sort: 20, Children: []menuSeed{
		{Code: "infra_dictionary", Type: "menu", Name: "字典管理", Path: "/infrastructure/dictionaries", Component: "Infrastructure/Dictionary", Icon: "BookOutlined", Sort: 1, APIKeys: []string{"dict_type_list", "dict_item_list", "dict_get"}, Children: []menuSeed{
			{Code: "infra_dictionary_type_create", Type: "button", Name: "新建字典类型", PermCode: "infrastructure:dict:type:create", Sort: 1, APIKeys: []string{"dict_type_create"}},
			{Code: "infra_dictionary_type_update", Type: "button", Name: "编辑字典类型", PermCode: "infrastructure:dict:type:update", Sort: 2, APIKeys: []string{"dict_type_update"}},
			{Code: "infra_dictionary_type_delete", Type: "button", Name: "删除字典类型", PermCode: "infrastructure:dict:type:delete", Sort: 3, APIKeys: []string{"dict_type_delete"}},
			{Code: "infra_dictionary_item_create", Type: "button", Name: "新建字典项", PermCode: "infrastructure:dict:item:create", Sort: 4, APIKeys: []string{"dict_item_create"}},
			{Code: "infra_dictionary_item_update", Type: "button", Name: "编辑字典项", PermCode: "infrastructure:dict:item:update", Sort: 5, APIKeys: []string{"dict_item_update"}},
			{Code: "infra_dictionary_item_delete", Type: "button", Name: "删除字典项", PermCode: "infrastructure:dict:item:delete", Sort: 6, APIKeys: []string{"dict_item_delete"}},
		}},
		{Code: "infra_file", Type: "menu", Name: "文件管理", Path: "/infrastructure/files", Component: "Infrastructure/File", Icon: "FolderOpenOutlined", Sort: 2, APIKeys: []string{"file_list", "file_download_ticket"}, Children: []menuSeed{
			{Code: "infra_file_upload", Type: "button", Name: "上传文件", PermCode: "infrastructure:file:upload", Sort: 1, APIKeys: []string{"file_upload"}},
			{Code: "infra_file_scan", Type: "button", Name: "重新扫描文件", PermCode: "infrastructure:file:scan", Sort: 2, APIKeys: []string{"file_rescan", "file_rescan_all"}},
			{Code: "infra_file_delete", Type: "button", Name: "删除文件", PermCode: "infrastructure:file:delete", Sort: 3, APIKeys: []string{"file_delete"}},
		}},
		{Code: "infra_job", Type: "menu", Name: "定时任务", Path: "/infrastructure/jobs", Component: "Infrastructure/Job", Icon: "FieldTimeOutlined", Sort: 3, APIKeys: []string{"job_list", "job_runs", "job_run_detail"}, Children: []menuSeed{
			{Code: "infra_job_create", Type: "button", Name: "新建任务", PermCode: "infrastructure:job:create", Sort: 1, APIKeys: []string{"job_create"}},
			{Code: "infra_job_update", Type: "button", Name: "编辑任务", PermCode: "infrastructure:job:update", Sort: 2, APIKeys: []string{"job_update"}},
			{Code: "infra_job_delete", Type: "button", Name: "删除任务", PermCode: "infrastructure:job:delete", Sort: 3, APIKeys: []string{"job_delete"}},
			{Code: "infra_job_status", Type: "button", Name: "启停任务", PermCode: "infrastructure:job:status", Sort: 4, APIKeys: []string{"job_status"}},
			{Code: "infra_job_trigger", Type: "button", Name: "执行任务", PermCode: "infrastructure:job:trigger", Sort: 5, APIKeys: []string{"job_trigger"}},
		}},
	}},
	{Code: "ai_integration", Type: "directory", Name: "AI 集成", Path: "/ai", Icon: "RobotOutlined", Sort: 30, Children: []menuSeed{
		{Code: "ai_llms_txt", Type: "menu", Name: "LLMs.txt", Path: "/ai/llms-txt", Component: "AI/LLMsTxt", Sort: 1},
		{Code: "ai_skills", Type: "menu", Name: "Agent Skills", Path: "/ai/skills", Component: "AI/Skills", Sort: 2, APIKeys: []string{"skills_list", "skills_get"}},
		{Code: "ai_mcp", Type: "menu", Name: "MCP Server", Path: "/ai/mcp", Component: "AI/MCP", Sort: 3},
	}},
}
