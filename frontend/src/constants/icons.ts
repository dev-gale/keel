/**
 * 菜单图标白名单（F-19/F-74）：只收录服务端种子菜单与页面实际使用的图标，
 * 避免整包引入 @ant-design/icons 造成首屏 chunk 膨胀。
 * 收录依据：server/internal/app/seed_data.go 菜单 Icon 字段 + services/menu.tsx 的兜底图标。
 */
import {
  ApartmentOutlined,
  ApiOutlined,
  AppstoreOutlined,
  BookOutlined,
  DashboardOutlined,
  FieldTimeOutlined,
  FileTextOutlined,
  FolderOpenOutlined,
  GlobalOutlined,
  IdcardOutlined,
  LoginOutlined,
  MenuOutlined,
  RobotOutlined,
  SettingOutlined,
  TeamOutlined,
  ToolOutlined,
  UserOutlined,
} from '@ant-design/icons';
import type { ComponentType } from 'react';

export type IconComponent = ComponentType<{ className?: string }>;

/** 菜单图标名（与后端 Icon 字段一致）→ 图标组件 */
export const ICONS: Record<string, IconComponent> = {
  ApartmentOutlined,
  ApiOutlined,
  AppstoreOutlined,
  BookOutlined,
  DashboardOutlined,
  FieldTimeOutlined,
  FileTextOutlined,
  FolderOpenOutlined,
  GlobalOutlined,
  IdcardOutlined,
  LoginOutlined,
  MenuOutlined,
  RobotOutlined,
  SettingOutlined,
  TeamOutlined,
  ToolOutlined,
  UserOutlined,
};

/**
 * 按名称取图标组件，未命中返回 undefined。
 * 兼容省略 Outlined 后缀的存量数据（如 "Dashboard" → DashboardOutlined）。
 */
export function getIcon(name?: string): IconComponent | undefined {
  if (!name) return undefined;
  if (ICONS[name]) return ICONS[name];
  const normalized = `${name.charAt(0).toUpperCase()}${name.slice(1)}Outlined`;
  return ICONS[normalized];
}
