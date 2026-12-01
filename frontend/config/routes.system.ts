import { protectedRoute } from './protectedRoute';

export const systemRoutes = [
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
];
