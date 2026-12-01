# 更新日志

本项目的所有重要变更都记录在此文件。

格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，
版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

## [未发布]

## [0.3.1] - 2026-12-01

### 新增

- `docs/release-workflow.md`：分支模型（`main` / `develop` / `release/*`）、
  版本号规则、GitHub 快照同步与校验清单
- 迁移 `000015_seed_navigation`：导航数据（73 条 API、51 个菜单、
  71 条菜单-API 关联）改为版本化 SQL，取代启动时的 Go 种子

### 变更

- Go 启动种子只保留引导数据与 `super_admin` 全量幂等授权
  （`INSERT ... ON CONFLICT DO NOTHING`），不再创建菜单与 API
- `/llms.txt` 的接口分组改为从 `sys_apis` 表读取，不再依赖编译期种子

### 修复

- **顶栏弹出二级菜单不显示图标**：ProLayout `BaseMenu` 的 `hasIcon`
  仅对 level 0 生效，导致顶栏下拉子项图标被置空。改为在
  `menuItemRender` 内按原生 DOM 结构重建标题节点
  （仅 horizontal 模式、非一级项生效，不影响侧栏 / 面包屑 / 选中态）
- 三个「AI 集成」菜单补齐图标（仅回填空值，不覆盖运维手工配置）
- 原型文档中的占位域名 `demo.keel.dev` / `localhost:8080` 替换为
  站内相对路径与 `https://<your-host>/mcp`

### 升级注意

- 新增迁移 `000015_seed_navigation`，启动时自动执行，幂等可重复运行
- 迁移账号需可绕过行级安全（文件内已设置 `row_security = off`
  与 `app.tenant_id`）
- 行为变更：被软删的种子菜单在重启后不再被重新创建

### 测试

- 新增 `seed_navigation_integration_test.go`：覆盖全新库、幂等重跑、
  全量授权、软删不复活、down no-op 五个用例
- e2e 增加顶栏二级菜单图标断言（弹出层图标 svg ≥ 7）

## [0.3.0] - 2026-11-30

首个开源版本。

### 新增

- DDD 四层模块化后端（handler / service / repository / dto）
- 不透明双 Token 认证：Access 仅内存、Refresh 走 HttpOnly Cookie，
  含轮换与重放检测，不使用 JWT
- Casbin 内存 RBAC：角色 → 菜单 → API 三级授权，outbox 可靠热更新
- 应用层请求响应加密：ECDH-P256 协商 + AES-256-GCM 双向密钥（可选）
- 统一审计日志：操作 / 登录 / 请求三类同表（`sys_logs`）
- AI 集成三件套：`GET /llms.txt`、`GET /api/v1/skills`、`POST /mcp`
  （内置只读 MCP Server）
- 可观测性：OpenTelemetry + Prometheus 指标、健康检查、备份恢复脚本

[未发布]: https://github.com/dev-gale/keel/compare/v0.3.1...HEAD
[0.3.1]: https://github.com/dev-gale/keel/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/dev-gale/keel/releases/tag/v0.3.0
