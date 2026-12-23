# Keel 开发入口

本项目是单实例 Go + PostgreSQL + Redis、Umi Max + React 管理端脚手架。主 Agent 和子 Agent 每次开始任务，第一步先读下方完整索引，再读涉及模块的 SKILL.md 和对应层规范，之后才按入口查源码。无需安装插件，不默认加载所有正文或扫描全仓。

## 模块索引

| 任务 | 按需读取 |
|---|---|
| 系统管理 | [用户](docs/modules/keel-user/SKILL.md) · [角色](docs/modules/keel-role/SKILL.md) · [菜单与按钮](docs/modules/keel-menu/SKILL.md) · [API 资源](docs/modules/keel-api/SKILL.md) · [组织](docs/modules/keel-org/SKILL.md) · [职位](docs/modules/keel-position/SKILL.md) · [公共选项](docs/modules/keel-options/SKILL.md) |
| 基础业务 | [字典](docs/modules/keel-dictionary/SKILL.md) · [文件](docs/modules/keel-file/SKILL.md) · [存储](docs/modules/keel-storage/SKILL.md) · [扫描](docs/modules/keel-scanner/SKILL.md) · [定时任务](docs/modules/keel-job/SKILL.md) · [统一日志](docs/modules/keel-audit/SKILL.md) |
| 页面与交互 | [工作台](docs/modules/keel-dashboard/SKILL.md) · [登录页](docs/modules/keel-login/SKILL.md) · [账户安全](docs/modules/keel-account/SKILL.md) · [导航与异常页](docs/modules/keel-navigation/SKILL.md) · [公共组件](docs/modules/keel-ui/SKILL.md) |
| 认证与授权 | [认证](docs/modules/keel-auth/SKILL.md) · [会话](docs/modules/keel-session/SKILL.md) · [令牌](docs/modules/keel-token/SKILL.md) · [验证码](docs/modules/keel-captcha/SKILL.md) · [MFA](docs/modules/keel-mfa/SKILL.md) · [OIDC](docs/modules/keel-oidc/SKILL.md) · [RBAC](docs/modules/keel-authz/SKILL.md) · [数据范围](docs/modules/keel-datascope/SKILL.md) |
| 服务边界 | [配置](docs/modules/keel-config/SKILL.md) · [装配](docs/modules/keel-assembly/SKILL.md) · [中间件](docs/modules/keel-middleware/SKILL.md) · [传输](docs/modules/keel-payload/SKILL.md) · [校验与分页](docs/modules/keel-shared/SKILL.md) · [OpenAPI](docs/modules/keel-openapi/SKILL.md) |
| 数据与一致性 | [数据库](docs/modules/keel-database/SKILL.md) · [迁移](docs/modules/keel-migrations/SKILL.md) · [Redis](docs/modules/keel-redis/SKILL.md) · [事务](docs/modules/keel-uow/SKILL.md) · [Outbox](docs/modules/keel-outbox/SKILL.md) |
| AI 集成 | [llms.txt](docs/modules/keel-llms/SKILL.md) · [运行时技能](docs/modules/keel-skills/SKILL.md) · [MCP](docs/modules/keel-mcp/SKILL.md) |
| 工程运维 | [可观测性](docs/modules/keel-observability/SKILL.md) · [健康及运维端口](docs/modules/keel-ops/SKILL.md) · [备份恢复](docs/modules/keel-backup/SKILL.md) · [部署资产](docs/modules/keel-deploy/SKILL.md) |

## 先判断改动范围

- [后端](server/AGENTS.md) 管分层、校验、事务、权限与接口；[前端](frontend/AGENTS.md) 管路由、请求和组件；[表设计](server/migrations/AGENTS.md) 管 DDL、索引、数据生命周期和回滚。跨层同时读对应规范；改 persistence 模型也要看表设计。
- 先看 `git status --short`，保留现有改动。以当前源码、SQL、接口契约、测试为证据；发现冲突先说明，修正对应文档。历史计划和原型不是已实现契约。只改所需模块，不修改生成物或复制整套实现。
- `docs/modules/` 是项目内开发文档，上表使用相对链接。根 `skills/` 是实例加载和提供给外部调用者的操作技能。两者不要混放。路径说明以仓库根为基准，模块内短文件名相对其所在包。

## AI 运行文件与 Git 边界（强制）

- 主 Agent、子 Agent 和工具产生的所有过程文件只允许写入仓库根 `.agents/`，按需创建。包括临时脚本、原型、计划、分析文档、报告、截图、日志、测试数据、临时 SQL 和交接文件。不得散落在根目录、子模块、docs、scripts 或工具专属目录；从子目录执行也必须使用同一根路径。无法指定安全输出位置时改用内存或标准输出，不得通过软链接绕过。
- 允许写入并随仓库分发的仅限正式项目代码（含测试与必要配置）、正式版本化 SQL 迁移、四份规范文件（根、后端、前端、表设计 AGENTS.md）、`docs/modules/keel-*/SKILL.md` 及必要的既有项目入口、引用和忽略规则。禁止将过程产物伪装为正式文件。
- 运行文件禁止暂存、强制添加、提交、打包或发布。只有用户明确授权才可提交；逐路径检查 `git status --short`、`git diff --cached --name-status` 和暂存差异，不批量添加，不覆盖他人修改。发现混入过程文件先停止提交并说明。

## 每次开发完成前同步模块文档（强制）

1. 按本次实际改动逐一更新涉及模块的 SKILL.md，跨模块同时维护；新增模块先按现有格式建档并加入上表，重命名、合并或删除时同步修正索引及关联链接。通用规则只在所属层维护。
2. 沿用 `name`（同目录名）和 `description` 元数据、标题、真实入口和关键符号、变更步骤、约束及副作用、最小验证和关联模块；涉及接口、表、权限、缓存或事务时写清变化。只写当前有效事实，不复制源码、不追加任务流水账。
3. 对照实际代码、SQL 和测试核实正文；逐项核对索引与目录一一对应、相对链接有效、验证命令可在新克隆中使用。文档未同步不能宣告完成，交付时说明更新的模块和验证范围。

## 端到端示例：新增资产分类 CRUD（示例，不是现有模块）

1. 对照职位或字典，先确定是简单实体还是主从关系。列出列表筛选、详情、写入、状态和删除的权限矩阵，指定谁可以读取哪些行，确认是否需要公共选项。
2. 例如以 `sys_asset_categories` 保存分类，按表设计新增一对版本 SQL。同步持久化模型、OpenAPI 分片、`/api/v1/asset-categories` 等实际路由登记和菜单按钮关联。不要更改旧基线。
3. 在 `server/internal/modules/basic/` 实现 DTO、仓储、用例和 handler；经 `server/internal/app/basic.go` 装配。只有需要可靠异步处理时才增加事务事件。测试编码冲突、非法输入、越权、回滚和软删后查询。
4. 在 `frontend/src/services/infrastructure/` 与 `frontend/src/pages/infrastructure/` 增加请求和页面，使用 `frontend/config/routes.infrastructure.ts` 注册静态路径并与菜单匹配。验证普通角色可见可用、无权不可调用、切换筛选后分页正确。
5. 新增对应开发技能并链接到上表；接口、表、权限或测试入口变更时，同一变更更新已有技能。技能写动作、约束、最小验证和真实入口，不复刻源代码。通用规则只改所属层 AGENTS.md。

## 提交前核对

- 运行 `git diff --check`。改 SQL 再执行 `go -C server run ./cmd/check -migrations`；合入前加 `-base <目标分支>`。按改动层运行相应测试和浏览器验证，明确区分已通过、跳过与未验证。
- 环境准备见 [README](README.md)，分支、提交和隔离测试要求见 [CONTRIBUTING](CONTRIBUTING.md)。只对专用测试资源执行集成测试，禁止清空共享数据、读取其他进程秘密或未经授权重启服务、变更凭据及发布。不要把个人路径或实际环境值写入开发文档。
