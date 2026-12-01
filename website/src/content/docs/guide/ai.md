---
title: AI 原生总览
description: llms.txt、Agent Skills 与 MCP Server 三件套的设计动机、各自定位与配合方式。
---

多数所谓的"AI 集成"是在后台加一个聊天框：用户提问，模型回答，答案靠人喂 prompt。
Keel 换了个方向——**把系统本身变成 Agent 可以理解、可以查阅、可以调用的对象**。

## 三件套解决三个不同的问题

| 问题 | 组件 | 回答 |
| --- | --- | --- |
| Agent 怎么知道这个系统有什么？ | `GET /llms.txt` | 机器可读的接口索引 |
| Agent 怎么知道该怎么做？ | `GET /api/v1/skills` | 操作知识（SKILL.md） |
| Agent 怎么真正执行？ | `POST /mcp` | 结构化工具调用 |

三者是 **发现 → 学习 → 执行** 的链条，不是三个互不相干的功能点。
缺任何一环，Agent 都得靠人实时喂上下文。

## 1. llms.txt：发现

```text
GET /llms.txt
Content-Type: text/plain; charset=utf-8
```

公开路由，不鉴权、不走 payload 加密，挂在 `/api/v1` 组之外：

```go
// server/internal/app/app.go
registerHealth(router, sqlDB, redisClient)
skills := aiintegration.NewSkills(skillsDirectory())
registerLLMs(router, db, skills, logger)
```

**关键设计：接口清单不是写死的，而是从 `sys_apis` 注册表读出来的。**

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

`sys_apis` 是 Casbin 策略的数据源，也是路由注册表的唯一真源。因此：

- 新增一个 API → 迁移里注册 → `/llms.txt` 自动出现
- 禁用一个 API（`status != 'enabled'`）→ `/llms.txt` 自动消失

索引永远不会和实现脱节。这是它和一份手写 `API.md` 的根本区别——
后者三个月后必然过期。

响应结构：

```markdown
# Keel

> 开源中后台管理系统，使用 Go、Gin 和 Umi Max，提供 API、Agent Skills 与 MCP 只读工具供 AI Agent 使用。

## 文档
- [项目仓库](https://github.com/dev-gale/keel)
- [部署注意事项](...)
- [接口延迟基线](...)

## 公开接口
- [健康检查](/health/ready) — PostgreSQL 和 Redis 就绪状态
- [llms.txt](/llms.txt) — 项目自描述索引

## 鉴权接口
使用 POST /api/v1/auth/login 获取 Access Token。业务接口要求 Authorization: Bearer <access_token>，并按 Casbin 授权。
/api/v1 使用 payload v1。先 POST /api/v1/auth/payload-key 建立加密通道，再按部署文档发送请求和解密响应。
- [Agent Skills](/api/v1/skills) — 查询操作技能清单与正文
- [MCP Server](/mcp) — POST，Streamable HTTP 单 JSON 响应，Bearer 鉴权...

## 核心接口（/api/v1）
### 用户管理
- GET /api/v1/users — 用户列表
...
```

注意 `## 鉴权接口` 段落里明确写了 **payload v1 的握手要求**。
这是必须的：Agent 如果不知道要加密，第一次调用 `POST /api/v1/auth/login` 会拿到 428
并且完全不知道原因。

## 2. Agent Skills：学习

技能是仓库里的 Markdown 文件，不是数据库内容：

```text
skills/
├── backup-ops/SKILL.md
├── system-health/SKILL.md
└── user-management/SKILL.md
```

每份 SKILL.md 以 frontmatter 开头：

```markdown
---
name: user-management
description: 查询、查看与禁用后台用户，包含登录、请求加密与分页示例。
---

# 用户管理

## 1. 建立加密通道并登录
...
```

解析规则很严格（`skills.go`）：

- `name` 必须与目录名一致，只允许 `[a-z0-9-]`
- `description` 必须非空
- 文件通过 `os.OpenRoot` 读取，路径穿越在系统调用层就被挡住

```go
func readSkill(root *os.Root, name string) (Skill, error) {
	filename := path.Join(name, "SKILL.md")
	info, err := root.Stat(filename)
	if err != nil {
		return Skill{}, err
	}
	if !info.Mode().IsRegular() {
		return Skill{}, errors.New("SKILL.md must be a regular file")
	}
	data, err := root.ReadFile(filename)
	if err != nil {
		return Skill{}, err
	}
	return parseSkill(data, name)
}
```

两个端点：

```text
GET /api/v1/skills         → { "items": [ { "name": ..., "description": ... } ] }
GET /api/v1/skills/:name   → { "name": ..., "description": ..., "content": "<完整 Markdown>" }
```

都走正常认证 + Casbin，API 行是 `skills_list` / `skills_get`，挂在 `ai_skills` 菜单下。
没被授予「AI 集成 → Agent Skills」菜单的角色，这两个接口是 403。

技能是**每次请求读磁盘**的，不缓存也不在启动时扫描。这带来一个实用的副作用：
改完 SKILL.md 不需要重启服务，Agent 下一次 `get_skill` 就能拿到新内容。

### 为什么用 Markdown 而不是 JSON Schema

因为操作知识天然是叙述性的。"备份前先确认磁盘剩余空间大于数据库大小的 2 倍，
如果不足先清理 `backups/` 下超过 7 天的归档，然后执行 `./scripts/backup-postgres.sh`"
——这段话无法用参数列表表达。

Schema 描述的是**接口形状**（那是 `tools/list` 的职责），
SKILL.md 描述的是**判断与流程**。两者不是竞争关系。

## 3. MCP Server：执行

```text
POST /mcp
Content-Type: application/json
Accept: application/json, text/event-stream
Authorization: Bearer <access_token>
```

协议版本 `2025-06-18`，兼容 `2025-03-26`：

```go
// server/internal/modules/aiintegration/mcp.go
const (
	protocolVersion = "2025-06-18"
	legacyVersion   = "2025-03-26"
)

func supportedProtocol(version string) bool {
	return version == protocolVersion || version == legacyVersion
}
```

传输是 Streamable HTTP 的单 JSON 响应模式（不流式）。实现是手写的最小 JSON-RPC 2.0，
没有引入第三方 MCP SDK：

```go
func (m *MCP) Register(router *gin.Engine, requireAuth gin.HandlerFunc) {
	originGuard := func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if !m.validOrigin(c.Request) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	}
	router.POST("/mcp", originGuard, requireAuth, m.Handle)
	router.GET("/mcp", originGuard, func(c *gin.Context) {
		c.Header("Allow", "POST")
		c.Status(http.StatusMethodNotAllowed)
	})
}
```

三个细节值得注意：

- **`/mcp` 挂在 `/api/v1` 之外**，因此不走 payload 加密，也不进 Casbin 的路由中间件
- **`requireAuth` 复用同一个 `auth.RequireAuth`**，Token 来源与 REST 完全相同
- **Origin 校验**：如果请求带 `Origin` 头，必须精确等于 `app.cors_allowed_origins` 中的某一项，
  防止浏览器端跨站调用

### 六个只读工具

| 工具 | 作用 | 权限（Casbin 判定的路由） |
| --- | --- | --- |
| `list_users` | 分页查询用户 | `GET /api/v1/users` |
| `get_system_status` | 健康检查与依赖状态 | 无（不需要授权） |
| `query_logs` | 查询统一审计日志 | `GET /api/v1/logs` |
| `list_skills` | 列出技能 | `GET /api/v1/skills` |
| `get_skill` | 读取技能正文 | `GET /api/v1/skills/:name` |
| `get_dict_items` | 按类型码查字典项 | `GET /api/v1/dicts/:code` |

每个工具都声明 `readOnlyHint: true`：

```go
t := tool{Name: name, Description: description, permission: permission, InputSchema: schema{
	Type: "object", Properties: properties, Required: required,
}}
t.Annotations.ReadOnlyHint = true
```

**全部只读是刻意的保守选择。** 让 Agent 调用写接口的风险远大于收益：
提示注入、模型误判、参数越界，任何一条都可能删掉生产数据。
读操作最坏的结果是数据泄漏，而那已经被 RBAC 与 RLS 拦住。

请求体上限 64 KiB（`maxMCPBody`），超出返回 400。

### 权限一致性

这是整个设计里最重要的一条：**MCP 工具调用复用同一个 `Authorize`**。

```go
// server/internal/app/app.go
aiintegration.NewMCP(aiintegration.ToolServices{
	Users: userService, Audit: auditService, Dictionary: dictService,
	Skills: skills, Scope: scopeResolver,
	Readiness: func(ctx context.Context) any { return readiness(ctx, sqlDB, redisClient) },
	Authorize: authzService.Authorize,
}, cfg.App.CORSOrigins).Register(router, auth.RequireAuth(authService))
```

```go
// tools.go（调用前的判定）
if tool.permission != "" {
	if err := m.authorize(ctx, http.MethodGet, tool.permission); err != nil {
		return nil, err
	}
}
```

含义是：

- Agent 所属角色没被授予「用户管理」菜单 → `list_users` 返回权限错误
  （JSON-RPC 错误码 `-32003`）
- 数据范围（`all` / `org` / `org_children` / `self`）同样生效
- 租户隔离同样生效

**Agent 不会因为"是 AI"获得任何额外权限。** 这是可以放心把长期令牌交给 Agent 的前提。

推荐做法：为 AI 单独创建一个低权限角色，只授予查询类菜单，用专用账号签发令牌。

### 接入 Claude Desktop

```bash
claude mcp add keel -- npx mcp-remote https://<your-host>/mcp \
  --header "Authorization: Bearer $TOKEN"
```

任何支持 Streamable HTTP 的 MCP 客户端都可以直连。
验证连通性：

```bash
curl -s https://<your-host>/mcp \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

响应是一份 JSON-RPC 结果，`result.tools` 里能看到六个工具与各自的 `inputSchema`。

## 三件套如何配合

一个真实的巡检场景：

```text
1. 人把 https://<your-host>/llms.txt 贴给 Agent
   → Agent 知道有 /api/v1/skills 与 /mcp，也知道 payload v1 的存在

2. Agent 调 get_skill("system-health")
   → 拿到「先查 /health/ready，再按 type=operation 巡检最近日志」的流程

3. Agent 调 get_system_status
   → PostgreSQL 与 Redis 均为 up

4. Agent 调 query_logs(type=operation, result=failed, start_at=...)
   → 发现 3 条失败的写操作，`module` 都指向 files

5. Agent 回报：「文件模块有 3 次写失败，均在 10:23，route 为 POST /api/v1/files」
```

每一步的权限都由发起请求的那个 Token 决定。如果这个 Token 的角色没有「日志查询」菜单，
第 4 步会返回 `-32003`，Agent 会如实报告"无权限查询日志"——
这比给出一个空结果要好得多。

## 安全边界

| 风险 | 处理 |
| --- | --- |
| Agent 越权操作 | 复用 RBAC 与数据范围，无旁路 |
| 令牌泄漏 | 建议专用低权限账号 + 短 TTL；会话可在管理端一键撤销 |
| 提示注入导致破坏 | MCP 工具全部只读，没有写入口 |
| 跨租户读取 | PostgreSQL RLS + 查询层显式 `tenant_id` |
| 端点被跨站滥用 | `/mcp` 校验 Origin，必须精确匹配白名单 |
| 请求体攻击 | 64 KiB 上限 + `utf8.Valid` + `json.Valid` 前置校验 |
| 技能路径穿越 | `os.OpenRoot` + name 白名单 `[a-z0-9-]` |

## 给系统加一个技能

1. 新建 `skills/<your-skill>/SKILL.md`
2. frontmatter 里 `name` 与目录名一致，`description` 一句话说清用途
3. 正文写：前置条件、具体步骤（带真实的 `curl` 或脚本调用）、如何验证结果、失败怎么处理
4. 不需要改代码，不需要迁移，不需要重启

技能目录通过 `KEEL_SKILLS_DIR` 环境变量可覆盖，默认解析顺序是
`$KEEL_SKILLS_DIR` → `../skills`（在 `server/` 下运行时）→ `skills`。

## 相关页面

- 加密握手与豁免清单：[应用层加密](/keel/guide/payload/)
- 授权如何被复用：[权限：Casbin 三级授权](/keel/guide/rbac/)
- 审计日志的查询参数：`/keel/guide/audit/`
- 源码：[github.com/dev-gale/keel](https://github.com/dev-gale/keel)
