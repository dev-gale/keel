// 路由以官方 Pro 精简模式为骨架，业务页面全部 hideInMenu，菜单由后端 Profile.menus 动态下发。
const protectedRoute = (path: string, name: string, component: string) => ({
  path,
  name,
  component,
  hideInMenu: true,
  access: 'canPath',
});

export default [
  {
    path: '/user',
    layout: false,
    routes: [
      { name: '登录', path: '/user/login', component: './user/login' },
      { name: '双因素验证', path: '/user/login/mfa', component: './user/login/mfa' },
    ],
  },
  { path: '/dashboard', name: '工作台', icon: 'smile', component: './Welcome' },
  { path: '/welcome', redirect: '/dashboard' },
  protectedRoute('/system/users', '用户管理', './system/user'),
  protectedRoute('/system/roles', '角色管理', './system/role'),
  protectedRoute('/system/menus', '菜单管理', './system/menu'),
  protectedRoute('/system/apis', 'API 管理', './system/api'),
  protectedRoute('/system/orgs', '组织架构', './system/org'),
  protectedRoute('/system/positions', '职位管理', './system/position'),
  protectedRoute('/system/logs', '日志查询', './system/log'),
  { path: '/system/logs/operations', redirect: '/system/logs' },
  { path: '/system/logs/logins', redirect: '/system/logs' },
  { path: '/system/logs/requests', redirect: '/system/logs' },
  protectedRoute('/infrastructure/dictionaries', '字典管理', './infrastructure/dictionary'),
  protectedRoute('/infrastructure/files', '文件管理', './infrastructure/file'),
  protectedRoute('/infrastructure/jobs', '定时任务', './infrastructure/job'),
  protectedRoute('/ai/llms-txt', 'LLMs.txt', './ai/llms-txt'),
  protectedRoute('/ai/skills', 'Agent Skills', './ai/skills'),
  protectedRoute('/ai/mcp', 'MCP Server', './ai/mcp'),
  protectedRoute('/account/security', '账户安全', './account/security'),
  { path: '/', redirect: '/dashboard' },
  { path: '/403', component: './exception/403', layout: false },
  { path: '*', component: './exception/404', layout: false },
];
