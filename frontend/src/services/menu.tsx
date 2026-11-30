import { AppstoreOutlined } from '@ant-design/icons';
import type { MenuDataItem } from '@ant-design/pro-components';
import type React from 'react';
import { getIcon } from '@/constants/icons';
import type { MenuNode } from './request';

function menuIcon(name?: string): React.ReactNode {
  const Icon = getIcon(name) ?? AppstoreOutlined;
  return <Icon />;
}

/** 单租户模式下隐藏租户相关菜单（后端租户能力保留）。 */
function isTenantMenu(menu: MenuNode): boolean {
  return menu.code.startsWith('system_tenant');
}

function toMenuData(menu: MenuNode): MenuDataItem | undefined {
  if (isTenantMenu(menu) || menu.type === 'button') return undefined;
  const children = (menu.children ?? [])
    .map(toMenuData)
    .filter((item): item is MenuDataItem => Boolean(item));
  if (menu.type === 'directory') {
    if (!children.length) return undefined;
    return {
      path: menu.path || `/__dir_${menu.id}`,
      name: menu.name,
      // 后端菜单名即最终展示文案，禁用 ProLayout 的 React Intl 查找，
      // 否则每条菜单都会打一条 "menu.xxx" Missing message 警告
      locale: false,
      icon: menuIcon(menu.icon),
      children,
    };
  }
  if (!menu.path) return undefined;
  return {
    path: menu.path,
    name: menu.name,
    locale: false,
    icon: menuIcon(menu.icon),
    children: children.length ? children : undefined,
  };
}

/** 把后端菜单树转换成 ProLayout 的菜单数据。 */
export function buildMenuRoutes(menus: MenuNode[]): MenuDataItem[] {
  return menus
    .map(toMenuData)
    .filter((item): item is MenuDataItem => Boolean(item));
}

/** 返回第一个可跳转的菜单路径。 */
export function firstMenuPath(menus: MenuNode[]): string | undefined {
  for (const menu of menus) {
    if (menu.type === 'menu' && menu.path) return menu.path;
    const child = menu.children ? firstMenuPath(menu.children) : undefined;
    if (child) return child;
  }
  return undefined;
}
