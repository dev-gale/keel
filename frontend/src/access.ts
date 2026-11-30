import { canPath, hasFeature, hasPermission, isSuper } from './services/access';
import type { Profile } from './services/request';

/**
 * Umi access 插件约定文件：把后端下发的角色/权限映射成前端判定函数。
 * @see https://umijs.org/docs/max/access
 */
export default function access(initialState: { profile?: Profile } | undefined) {
  const profile = initialState?.profile;

  return {
    canAdmin: isSuper(profile),
    canTenant: isSuper(profile) && hasFeature(profile, 'tenant'),
    hasPermission: (permission: string) => hasPermission(profile, permission),
    canPath: (route: { path?: string }) => canPath(profile, route.path ?? ''),
  };
}
