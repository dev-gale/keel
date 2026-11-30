import type { Profile } from './request';

export interface InitialState {
  profile?: Profile;
  settings?: Record<string, unknown>;
}

const PUBLIC_PATHS = ['/dashboard', '/403', '/404'];

/** 判断当前账号是否拥有某个权限码，拥有 * 权限即拥有所有权限。 */
export function hasPermission(profile: Profile | undefined, permission: string): boolean {
  if (!profile) return false;
  return hasFullAccess(profile) || profile.permissions.includes(permission);
}

/** 判断当前账号是否可访问某个路由，前端守卫仅改善体验，鉴权以后端 RequireAuth + Casbin 为准。 */
export function canPath(profile: Profile | undefined, path: string): boolean {
  if (!profile) return false;
  if (PUBLIC_PATHS.includes(path) || path.startsWith('/account/') || path.startsWith('/user/')) {
    return true;
  }
  if (hasFullAccess(profile)) return true;
  return flattenPaths(profile.menus).includes(path);
}

export function isSuper(profile: Profile | undefined): boolean {
  return Boolean(profile?.roles.includes('super_admin'));
}

export function hasFeature(profile: Profile | undefined, feature: 'tenant'): boolean {
  return Boolean(profile?.features?.[feature]);
}

function hasFullAccess(profile: Profile): boolean {
  return isSuper(profile) || profile.permissions.includes('*');
}

function flattenPaths(menus: Profile['menus']): string[] {
  return menus.flatMap((menu) => [menu.path, ...flattenPaths(menu.children ?? [])]).filter(Boolean);
}
