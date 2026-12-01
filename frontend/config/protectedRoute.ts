// 业务页面由后端 Profile.menus 提供导航，静态路由只负责匹配与权限守卫。
export function protectedRoute(path: string, name: string, component: string) {
  return { path, name, component, hideInMenu: true, access: 'canPath' };
}
