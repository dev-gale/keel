---
name: keel-dashboard
description: 修改工作台统计卡、快捷入口、最近操作，或排查登录后首页缺项和越权请求时使用。
---
# 维护工作台

在 `frontend/src/pages/Welcome.tsx` 的 `Welcome` 中聚合当前用户可见的数据，不另建全量统计接口。
`frontend/config/routes.shell.ts` 的 `dashboardRoutes` 将 `/dashboard` 映射到该页，旧地址 `/welcome` 重定向到这里。

## 数据和权限
- 从 `@@initialState` 读取 `profile`。`frontend/src/services/access.ts` 的 `canPath` 同时过滤 `visibleCards` 和发起请求的卡片；只隐藏界面仍会发请求。
- `listUsers`、`listRoles`、`listFiles` 以 `page_size=1` 读取 `total`；`listOrgs` 返回树，用 `countOrgNodes` 递归计数。
- `frontend/src/services/system/log.ts` 的 `listLogs` 独立请求 `type=operation`、`mine=1`、`page_size=8`，不依赖日志菜单可见性。接口授权由服务端执行。

## 变更步骤
1. 新增统计时同步 `StatKey`、`stats` 初值和 `STAT_CARDS`，核对 `path` 与实际业务路由一致。
2. 保留 `Promise.allSettled` 和清理时的 `cancelled` 检查。单卡请求失败保留占位，不把未知数写成零。
3. 调整快捷入口时从 `flattenMenus` 的结果选有路径的 `menu`，按原顺序取前八项；保留无菜单提示。
4. 区分日志空数组与失败的 `null`：前者显示空态，后者隐藏整卡。

## 最小验证
从仓库根执行 `node --test frontend/tests/routes.test.cjs` 和 `npm --prefix frontend run typecheck`。
另核对只有部分菜单的用户不会请求不可见统计，日志拒绝访问时其他卡片仍可显示。

关联技能：[keel-navigation](../keel-navigation/SKILL.md)、[keel-ui](../keel-ui/SKILL.md)。
