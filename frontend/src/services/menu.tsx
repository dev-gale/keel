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

/**
 * 顶栏（horizontal）弹出层里的二级项会被 BaseMenu 的 `hasIcon` 判定（仅 level 0 给图标）剥掉 icon。
 * 这里在 menuItemRender 内按 BaseMenu 原样的 DOM 结构重建标题节点，把 item.icon 放回去。
 * 以下情况原样返回 dom：非顶栏模式（侧栏 inline/vertical 不受影响）、一级项（本来就有图标，避免重复）、
 * 没有图标、外链（走 BaseMenu 自己的分支）。
 */
export function renderMenuItemContent(
  item: MenuDataItem & { isUrl?: boolean },
  dom: React.ReactNode,
  menuProps?: { mode?: string; baseClassName?: string; hashId?: string },
  topLevelPaths?: Set<string>,
): React.ReactNode {
  if (menuProps?.mode !== 'horizontal') return dom;
  if (topLevelPaths?.has(item.path ?? '')) return dom;
  if (!item.icon) return dom;
  if (item.isUrl) return dom;

  const bc = menuProps?.baseClassName ?? 'ant-pro-base-menu';
  const hashId = menuProps?.hashId ?? '';
  const cls = (...parts: Array<string | false | undefined>) => parts.filter(Boolean).join(' ');
  return (
    <div className={cls(`${bc}-item-title`, hashId)}>
      <span className={cls(`${bc}-item-icon`, hashId)}>{item.icon}</span>
      <span className={cls(`${bc}-item-text`, hashId, `${bc}-item-text-has-icon`)}>{item.name}</span>
    </div>
  );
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
