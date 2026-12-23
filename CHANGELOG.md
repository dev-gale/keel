# 更新日志

本项目的所有重要变更都记录在此文件。

格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，
版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

## [1.0.0] - 2026-12-23

### 新增

- 菜单支持多级目录：目录可嵌套，按钮不计入导航；登录返回的菜单树完整保留各层级。
- 本地开发可通过 `PAYLOAD_ENCRYPTION=disabled` 或 `-plaintext` 关闭应用层加密，仅限开发环境；前端自动识别传输模式。
- 字典管理改为可拖拽 Splitter 主从布局，工作台与字典列表迁移到 Listy。
- 新增根、后端、前端、表设计四份 AGENTS.md 与 `docs/modules` 模块开发文档。
- 新增 `go -C server run ./cmd/check`：迁移文件检查、gofmt、vet、测试、govulncheck 与前端检查；Windows、macOS、Linux 无需 Bash 或 Make。

### 变更

- 开发入口统一为 `go -C server run ./cmd/api`、`./cmd/migrate` 和 `npm --prefix frontend run dev`；前端环境变量改用 cross-env 设置。
- 移除根 `scripts/` 与仓库内打包配置，Compose 使用外部提供的 `KEEL_SERVER_IMAGE`、`KEEL_WEB_IMAGE`。
- 官网、官网 Nginx 配置和 Agent 编排插件迁出为独立项目。
- 安全升级：Go 1.27.5、go-jose v4.1.9、golang.org/x/net v0.64.0，axios 0.36.0 与 domutils 4.1.2 通过 overrides 升级。

### 已知限制

- Umi 4 依赖的 react-router 6.30.6 存在高危公告，修复版本 7.x 与 Umi 4 不兼容。CI 依赖审计门禁调整为 critical，待 Umi 支持后升级。

### 升级注意

- 基线仍为 `000016_single_instance_baseline`，无新增迁移；API 不在启动时迁移。
- Go 最低版本提升到 1.27.5。

## [0.4.0] - 2026-12-01

**破坏性变更**：移除全部多租户（租户 / 套餐 / RLS / 平台会话）能力，
改为单实例部署。**不支持旧库原地升级**，必须使用全新空数据库。

### 新增

- 官网 `website/`（Astro 7.4 + Starlight 0.43，25 页）：框架指南、
  参考文档、界面预览、明暗双主题、龙骨脊梁 + K 字形 Logo
- 后端装配按域拆分：`app/system.go`、`app/basic.go`、`app/aiintegration.go`
  编排各模块，业务模块以 `module.go` 自装配；`app.go` 只保留启动与生命周期
- 生产 router builder 与冻结路由基线契约测试（缺登记必失败 / 边界 /
  重复装配拒绝 / 导航与下载票据）
- 前端路由与请求按域拆分：`routes.ts` 只合并 `routes.*.ts` 片段，
  services 按 `system/` `infrastructure/` `ai/` 归放
- 独立迁移凭据：`MIGRATION_DATABASE_DSN`（`keel_migrator`，仅 DDL）
  与 `DATABASE_DSN`（`keel_app`，仅 DML）分离，API 启动不再执行迁移
- `scripts/check-migrations.sh`：迁移文件名、版本唯一性、up/down 配对、
  相对目标分支递增的门禁

### 变更

- **单实例基线** `000016_single_instance_baseline`：无租户 / 套餐表、
  无 tenant 列、无 RLS；冻结 67 API / 51 菜单 / 71 菜单-API 关联
  （`000001–000015` 从活跃迁移链移除，历史由旧 tag 保留）
- Compose 切换为 `keel-single` 项目，端口 55432 / 56379 / 18081，
  依赖一次性迁移完成后再启动 API
- 字典与任务的业务种子归各自模块，由组合层在原事务调用
- 官网首页主按钮与区块统一「快速开始」；参考文档侧栏按阅读逻辑排序，
  快速开始置顶；特性卡等高布局（桌面 3+2 / 中屏 2+2+1 / 窄屏单列）

### 移除

- `server/internal/modules/system/tenant/`、`platform/database/tenant.go`
  及所有租户池、RLS 上下文、平台会话分支
- `frontend/src/features/tenant/`、租户 API 请求、默认 `tenant_code` 特判
- 多租户相关环境变量（`RUNTIME_DATABASE_DSN`、`RUNTIME_DB_PASSWORD`）
  与官网租户章节 / 卖点

### 升级注意

- **必须新建空数据库**：基线 `000016` 从零构建 schema，API 不再自动建表；
  先 `deploy/postgres-init.sh` 建角色，再 `make migrate-up`
- 迁移状态表位于 `keel_migrations.schema_migrations`，
  通过 `x-migrations-table` 参数指定，应用角色无权访问该 schema
- 旧开发库、旧卷、旧会话存储不迁移、不清理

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

[未发布]: https://github.com/dev-gale/keel/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/dev-gale/keel/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/dev-gale/keel/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/dev-gale/keel/releases/tag/v0.3.0
