# 已隔离：租户管理前端代码（F-78）

本项目当前采用**单租户**模式，租户相关菜单不再由后端下发，登录页也不再要求租户编码。

后端能力仍完整保留（`sys_tenants`、`sys_tenant_packages`、RLS、`/tenants`、`/tenant-packages`、
`/auth/switch-tenant` 路由与 `platform` 鉴权），因此页面代码保留在 `src/features/tenant/`
做前端隔离：不在 Umi 的 `src/pages/` 约定路由扫描范围内，也不会被误认为可用功能。

## 恢复多租户的步骤

1. 把本目录移回 `src/pages/system/tenant`。
2. 在 `config/routes.ts` 恢复：
   - `{ path: '/system/tenant-packages', redirect: '/system/tenants' }`
   - `protectedRoute('/system/tenants', '租户列表', './system/tenant')`
3. 在 `server/internal/app/seed_data.go` 恢复 6 条 `system_tenant*` 菜单种子（含 API 关联）。
4. 登录页 `src/pages/user/login/index.tsx` 恢复租户编码输入，并把 `loginRequest` 第一个参数改为该值。
