---
title: AI 原生总览
description: llms.txt、Agent Skills 与 MCP 三件套的设计动机、分工、权限一致性与扩展方式。
---

多数所谓的"AI 集成"是在后台右上角加一个聊天框：用户提问，模型回答，答案靠人喂 prompt。这种方案下，系统对 Agent 仍是黑箱——它不知道有哪些接口，不知道加密怎么握手，也不知道操作该按什么顺序。

Keel 换了个方向：**把系统本身变成 Agent 可发现、可理解、可调用的对象。**

## 为什么不是聊天框

| 聊天框方案 | Keel 的三件套 |
| --- | --- |
| 知识写在 prompt 里，代码变了 prompt 不知道 | 索引从 `sys_apis` 注册表实时生成 |
| 每次对话从零开始，没有操作规范 | 技能是仓库里的 Markdown，可版本化、可评审 |
| 想让它真做事，只能人肉复制粘贴或临时写脚本 | MCP 提供协议化的工具调用通道 |
| 权限靠"提示它只读"，没有强制 | 复用 Casbin，Agent 的权限边界与人完全一致 |

一句话：聊天框解决"对话"，三件套解决"能不能干活、干得对不对、有没有越权"。

## 三者分工

| 问题 | 组件 | 端点 |
| --- | --- | --- |
| 这个系统有什么？ | `llms.txt`（发现） | `GET /llms.txt` |
| 这类任务该怎么做？ | Skills（操作知识） | `GET /api/v1/skills`、`GET /api/v1/skills/:name` |
| 怎么真正执行？ | MCP（调用通道） | `POST /mcp` |

链条是**发现 → 学习 → 执行**。Agent 先读 `llms.txt` 弄清接口地图，再按需读技能了解握手与参数细节，最后通过 MCP 或 REST 落地。缺任何一环，Agent 都会掉回"人肉 prompt"。

## llms.txt：发现

`GET /llms.txt` 返回 `text/plain`，内容是 Markdown 索引：项目简介、公开接口、鉴权方式、按分组列出的 `/api/v1` 接口。

关键设计在**路由元数据的来源**。`server/internal/modules/aiintegration/llmstxt.go` 的 `RegisterLLMs` 接收一组 `RouteGroup{Method, Path, Group, Label}`，装配层从 `sys_apis` 读出来：

```go
// server/internal/app/aiintegration.go
func registerLLMs(router *gin.Engine, db *gorm.DB, skills aiintegration.Skills, logger *slog.Logger) {
	var apis []model.API
	if db != nil {
		if err := db.Where("status = 'enabled' AND deleted_at IS NULL").Find(&apis).Error; err != nil {
			logger.Warn("load API registry for llms.txt", "error", err)
		}
	}
	routes := make([]aiintegration.RouteGroup, 0, len(apis))
	for _, api := range apis {
		routes = append(routes, aiintegration.RouteGroup{
			Method: api.Method, Path: api.Path, Group: api.GroupName, Label: api.Name,
		})
	}
	skills.RegisterLLMs(router, routes, logger)
}
```

于是三件事自动成立：新增 API 并在 `sys_apis` 注册后索引自动出现；禁用 API 后索引自动消失；索引永远不会和实现脱节。

它和 `verifyRouteRegistry` 是一对：受保护路由没有注册进 `sys_apis` 会让进程启动失败。因此索引的来源始终可信。`llms.txt` 无需认证，只暴露路由形状与名称，不含表结构、凭据或内部实现。

## Skills：操作知识

技能是仓库根 `skills/` 下的目录，每个目录一个 `SKILL.md`：

```text
skills/
├── backup-ops/SKILL.md        备份、校验、恢复演练
├── system-health/SKILL.md     健康巡检与日志排查
└── user-management/SKILL.md   用户查询与禁用
```

读取逻辑在 `server/internal/modules/aiintegration/skills.go`：`List()` 扫目录返回 `name` + `description`，`Get(name)` 返回正文。文件访问用 `os.OpenRoot` 限制在技能根内，名称正则 `^[a-z0-9-]+$` 挡住路径穿越，`SKILL.md` 必须是普通文件而非符号链接。

`SKILL.md` 以 YAML frontmatter 开头，`name` 必须等于目录名、`description` 必填；不合规的目录在 `List` 中被跳过，`Get` 则返回错误。

为什么用 Markdown 而不是 JSON Schema：操作知识天然是叙述性的（"先握手拿 `key_id`，再用它派生密钥；收到 428 就重新握手"），压成参数表会失真。技能的目标读者是模型，格式越接近人写的手册越好。

## MCP：调用通道

`POST /mcp` 实现 Model Context Protocol，协议版本 `2025-06-18`（兼容 `2025-03-26`），Streamable HTTP、单 JSON 响应、无第三方 SDK 依赖。鉴权复用普通 `Authorization: Bearer <access_token>`。

六个工具，**全部只读**（`tools.go:71-92`）：

| 工具 | 对应权限 | 说明 |
| --- | --- | --- |
| `list_users` | `GET /api/v1/users` | 分页查询用户，支持 `status` 过滤 |
| `get_system_status` | 无 | 复用 `/health/ready` 的探测结果 |
| `query_logs` | `GET /api/v1/logs` | 按 `type`/`username`/`result`/时间窗查审计日志 |
| `list_skills` | `GET /api/v1/skills` | 列出技能 |
| `get_skill` | `GET /api/v1/skills/:name` | 读取技能正文 |
| `get_dict_items` | `GET /api/v1/dicts/:code` | 按类型码取启用字典项 |

只读是刻意的保守选择：Agent 的写操作风险远高于读，而读已覆盖绝大多数"帮我看一下"的场景。要写，走 REST 或让人来点。

## 权限一致性

MCP 工具不另建权限体系。装配时注入 REST 用的同一个 `Authorize`：

```go
// server/internal/app/app.go
aiintegration.NewMCP(aiintegration.ToolServices{
	Users: userService, Audit: auditService, Dictionary: dictService, Skills: skills,
	Scope: scopeResolver, Readiness: ...,
	Authorize: authzService.Authorize,
}, cfg.App.CORSOrigins).Register(router, auth.RequireAuth(authService))
```

工具调用前按 `GET + 该工具对应的 API 路径` 做一次 Casbin 判定：

```go
// server/internal/modules/aiintegration/tools.go
if tool.permission != "" {
	if err := m.authorize(ctx, http.MethodGet, tool.permission); err != nil {
		return nil, err
	}
}
return tool.call(ctx, input.Arguments)
```

于三件事自动成立：

- 角色没被授予「用户管理」菜单 → `list_users` 返回权限错误
- 数据范围（`all` / `org` / `org_children` / `self`）同样生效
- 组织数据范围同样生效：MCP 使用同一个 Access Token，查询用户和审计日志时按该用户的角色范围过滤，不因工具调用扩大可见范围

**Agent 不会因为"是 AI"获得任何额外权限。** 反过来也有用：给 AI 单独建一个低权限账号，只授查询类菜单，短 TTL 令牌，人与 Agent 的审计都落在 `sys_logs`。

## 给自己的模块加 Skill

三步，不改代码、不加迁移：

1. 新建 `skills/<your-skill>/SKILL.md`，`name` 与目录名一致，`description` 写一句"能做什么"
2. 正文写清前置条件（是否需要 payload 握手）、步骤、验证方式、失败处理；命令用带语言标记的代码块；不写真实域名与凭据
3. 确认技能目录可被找到：`KEEL_SKILLS_DIR` 优先，从 `server/` 启动时回落 `../skills`，否则用相对 `skills`

`List`/`Get` 每次请求读磁盘，改正文不需要重启；新增目录后调一次 `GET /api/v1/skills` 确认已可见。接口路径改了要同步改技能，否则 Agent 会照着过期说明调用。

## 安全边界

| 风险 | 处理方式 |
| --- | --- |
| Agent 越权 | 复用 RBAC 与数据范围，无旁路 |
| 越范围读取用户或日志 | 复用 REST 所用的数据范围与查询服务 |
| 提示注入诱导写操作 | 工具集只读，没有写入口 |
| 令牌泄露 | 专用低权限账号 + 短 TTL，会话可随时撤销 |
| 端点滥用 | `/mcp` 要求 Bearer；`Origin` 若存在必须单值且命中 `CORS_ALLOWED_ORIGINS`，否则 403 |
| 请求体过大 | `/mcp` 请求体上限 64 KiB |
| 技能目录穿越 | `os.OpenRoot` + 名称正则 + 拒绝符号链接 |
| 审计缺失 | MCP 调用同样产生 request 行（`route_path` 为 `/mcp`） |

注意 `/mcp` 不在 `/api/v1` 下，**不走 payload 加密层**，body 是普通 JSON。因此反向代理必须显式转发 `/mcp` 与 `/llms.txt`，否则外部 Agent 无法接入，见[部署与运维](/keel/guide/deploy/)。

## 下一步

- [LLMs.txt](/keel/docs/llms-txt/) —— 索引生成机制
- [Agent Skills](/keel/docs/skills/) —— SKILL.md 格式与三个内置技能
- [MCP Server](/keel/docs/mcp/) —— 完整工具签名与客户端接入
- [权限：Casbin 三级授权](/keel/guide/rbac/) —— 工具权限怎么落到策略上
