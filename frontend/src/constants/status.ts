/**
 * 全局状态枚举收敛（F-70）：antd valueEnum 形态，供 ProTable 列与查询表单复用。
 * 均提取自现有页面内联定义，键以后端枚举为准。
 */

/** 通用启停状态（用户/角色/菜单/API/组织/职位/字典/任务等） */
export const STATUS_ENUM = {
  enabled: { text: '启用', status: 'Success' },
  disabled: { text: '停用', status: 'Error' },
} as const;

/** 后端启停状态枚举键 */
export type EntityStatus = keyof typeof STATUS_ENUM;

/** 菜单类型（system/menu） */
export const MENU_TYPE_ENUM = {
  directory: { text: '目录' },
  menu: { text: '菜单' },
  button: { text: '按钮' },
} as const;

/** 角色数据范围（system/role） */
export const DATA_SCOPE_ENUM = {
  all: { text: '全部数据' },
  custom_org: { text: '自定义组织' },
  org: { text: '本组织' },
  org_children: { text: '本组织及下级' },
  self: { text: '仅本人' },
} as const;

/** HTTP 方法（system/api） */
export const HTTP_METHOD_ENUM = {
  GET: { text: 'GET' },
  POST: { text: 'POST' },
  PUT: { text: 'PUT' },
  PATCH: { text: 'PATCH' },
  DELETE: { text: 'DELETE' },
} as const;

/** 文件扫描状态（infrastructure/file，供 F-15 内联映射迁移 valueEnum） */
export const FILE_SCAN_STATUS_ENUM = {
  pending_scan: { text: '待扫描' },
  scanning: { text: '扫描中' },
  clean: { text: '已通过' },
  infected: { text: '已隔离' },
  failed: { text: '扫描失败' },
} as const;
