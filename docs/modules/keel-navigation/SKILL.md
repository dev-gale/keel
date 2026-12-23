---
name: keel-navigation
description: 新增业务路由、调整动态菜单或登录守卫、排查直达地址被拒绝及 403、404 回退异常时使用。
---
# 维护导航与异常页

分开检查静态路由匹配、后端菜单数据和实际接口授权。侧栏出现链接并不代表请求已获准。

## 定位契约
- `frontend/config/routes.ts` 组装路由；`frontend/config/protectedRoute.ts` 的 `protectedRoute` 设置 `hideInMenu: true` 与 `access: 'canPath'`。
- `frontend/src/app.tsx` 的 `getInitialState` 尝试恢复会话，`layout` 通过 `frontend/src/services/menu.tsx` 的 `buildMenuRoutes` 将 `profile.menus` 转为导航。
- `frontend/src/access.ts` 对接 `frontend/src/services/access.ts` 的 `canPath`。无 `profile` 时拒绝；有身份时检查例外路径、`super_admin`、通配权限或嵌套菜单路径，普通管理员没有角色名特权。
- `hasPermission` 检查操作权限，不替代路径判断；接口仍由后端认证与 Casbin 授权。

## 变更步骤
1. 在所属域路由数组增加页面，核对后端菜单的 `path` 和组件路径；不要将业务页放在通配路由之后。
2. 排查跳转时先看 `app.tsx` 的登录与 MFA 豁免，再查 `buildLoginUrl` 生成的回跳地址，避免登录循环。
3. 保持 `frontend/config/routes.shell.ts` 的 `fallbackRoutes` 在末尾：根路径跳工作台，`/403` 与最后的 `*` 均关闭布局。
4. 分别检查 `frontend/src/pages/exception/403/index.tsx` 回到 `/`、`frontend/src/pages/exception/404/index.tsx` 的 `Exception404` 回到 `/welcome`，两者最终指向 `/dashboard`。

## 最小验证
执行 `node --test frontend/tests/routes.test.cjs`，核对路由顺序、旧地址重定向及嵌套菜单授权。
涉及布局或菜单渲染时再执行 `npm --prefix frontend run typecheck`。

关联技能：[keel-dashboard](../keel-dashboard/SKILL.md)、[keel-login](../keel-login/SKILL.md)。
