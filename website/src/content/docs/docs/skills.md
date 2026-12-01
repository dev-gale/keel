---
title: Agent Skills
description: SKILL.md 格式、三个内置技能、加载机制与新增技能的方法
---

Agent Skills 是仓库自带的 Markdown 操作手册：每个技能描述一类任务的完整步骤（登录、巡检、备份恢复），AI Agent 读取后可以照做，不需要猜测加密流程与参数含义。与 MCP 的区别是 Skills 只提供**知识**，MCP 提供**可执行工具**。

## 存储与加载

技能放在仓库根的 `skills/` 目录，每个技能一个子目录，目录内一个 `SKILL.md`：

```text
skills/
  backup-ops/SKILL.md
  system-health/SKILL.md
  user-management/SKILL.md
```

目录定位逻辑在 `server/internal/app/aiintegration.go` 的 `skillsDirectory()`，优先级：

1. 环境变量 `KEEL_SKILLS_DIR`；
2. 若 `../skills` 存在且当前目录有 `go.mod`（即从 `server/` 启动），用 `../skills`；
3. 否则用相对路径 `skills`。

因此从仓库根、从 `server/`、或把二进制度量进镜像时都能找到技能目录；容器里建议显式设置 `KEEL_SKILLS_DIR`。

读取实现在 `skills.go`，用 `os.OpenRoot` 把文件访问限制在技能根目录内，配合名称正则做路径穿越防护：

```go
var skillNamePattern = regexp.MustCompile(`^[a-z0-9-]+$`)
```

`List()` 遍历根目录，跳过非目录、名字不合规、缺 `SKILL.md` 的条目（`fs.ErrNotExist` 视为跳过而非错误）。`Get(name)` 先校验名称，再读 `name/SKILL.md`，且要求是普通文件（非符号链接）。

## SKILL.md 格式

文件必须以 YAML frontmatter 开头，包含 `name` 与 `description` 两个字段：

```markdown
---
name: user-management
description: 查询、查看与禁用后台用户，包含登录、请求加密与分页示例。
---

# 用户管理

## 1. 建立加密通道并登录
...
```

解析规则（`parseSkill`）：

| 规则 | 违反时 |
| --- | --- |
| 首行必须是 `---` | `missing skill frontmatter` |
| 必须有闭合的 `---` | `unclosed skill frontmatter` |
| frontmatter 必须是合法 YAML | 直接返回 YAML 解析错误 |
| `name` 必须等于目录名 | `skill name must match its directory and description must be present` |
| `description` 不能为空 | 同上 |

`name` 与目录名强一致这一点很关键：`llms.txt` 与 `skills` 列表都用目录名做标识与路由参数，两者错位会导致链接 404。

`description` 会被 `strings.TrimSpace`，在 `llms.txt` 中还会被压缩成单行。它应该是一句话说明「这个技能能做什么」，因为 AI 先读列表再决定展开哪个。

正文格式自由，但实践上建议：

- 用二级标题分步骤，步骤顺序即为执行顺序；
- 命令、请求、JSON 片段用带语言标记的代码块；
- 涉及 payload 加密时，明确写「需要先握手」而不是假设读者知道；
- 不写具体域名与凭据，用占位符。

## 三个内置技能

### user-management

用户查询与禁用。覆盖完整链路：`POST /api/v1/auth/payload-key` 握手、密钥派生、`POST /api/v1/auth/login` 取 `data.access_token`、带 `X-Payload` 请求 `GET /api/v1/users`。

关键细节：分页 `page` 从 1 开始、`page_size` 上限 100；列表返回 `data.items`/`data.total`/`data.page`/`data.page_size`；禁用走 `PUT /api/v1/users/:id/status` 提交 `{"status":"disabled"}`，加密后发送；403 时检查「用户安全操作」权限（`system:user:assign`）与数据范围。

### system-health

健康巡检。先用 `/health/live` 与 `/health/ready` 定位故障层：`postgres:false` 说明数据库不通（此时 `redis` 字段被省略），`postgres:true, redis:false` 说明数据库正常但 Redis 检查失败。

然后用 `GET /api/v1/logs` 按 `type=request|login|operation` 加 `result`、`username`、`start_at`/`end_at` 巡检。时间戳必须是 RFC3339，跨度上限 90 天。看 `result`、`status_code`、`reason_code`、`latency_ms`，用 `request_id` 串联同一次请求的多条记录。

### backup-ops

备份与恢复演练。三个步骤对应 `scripts/` 下的三个脚本：`make backup` 生成 `.dump` + `.sha256` + `.meta.json`；`make verify-restore FILE=...` 在临时库验证（检查 `migration_dirty`、迁移版本与关键表计数）；`make restore FILE=...` 将当前基线归档恢复到另一个预先配置角色、尚未迁移的空库，需交互确认。

技能里特别强调：数据库备份只含文件元数据，实际上传对象要按存储后端单独备份。

## 接口

| 方法 | 路径 | 返回 |
| --- | --- | --- |
| `GET` | `/api/v1/skills` | `{"items":[{"name":"...","description":"..."}]}` |
| `GET` | `/api/v1/skills/:name` | `{"name":"...","description":"...","content":"<SKILL.md 全文>"}` |

两个端点都在受保护组，需要 `RequireAuth` + Casbin 授权，对应 `sys_apis` 中分组为 `AI 集成` 的两行（`GET /api/v1/skills` 与 `GET /api/v1/skills/:name`），并挂到 `ai_skills` 菜单。`content` 是原始文件内容（含 frontmatter），便于客户端自行渲染。

名称不合法返回 400（`skill name must contain only lowercase letters, digits and hyphens`）；名称合法但不存在返回 404（`skill not found`）。

`skills` 目录整体读取失败时，`GET /api/v1/skills` 返回 500；单个技能文件格式错误会让整个列表接口失败，错误信息形如 `read skill "xxx": ...`。因此新增技能后建议先跑一次列表接口。

## 通过 MCP 访问

MCP 暴露了 `list_skills` 与 `get_skill` 两个工具，与上面的 REST 端点等价，见 [MCP Server](/keel/docs/mcp/)。

## 新增技能

1. 在 `skills/` 下建目录，目录名只用小写字母、数字与连字符：

```bash
mkdir -p skills/dict-ops
```

2. 写 `SKILL.md`，`name` 严格等于目录名：

```markdown
---
name: dict-ops
description: 查询与维护字典类型和字典项，包含分页与编码查询示例。
---

# 字典维护

## 1. 按编码读取字典项

```http
GET /api/v1/dicts/user_status
```

返回启用状态的字典项列表，包含 `label`、`value`、`color`。
```

3. 验证：

```bash
curl -sS -H "Authorization: Bearer $TOKEN" https://<your-host>/api/v1/skills \
  -H "X-Payload: v1.<key_id>.<seq>.<tag>"
```

新技能无需改代码，也无需新增 `sys_apis` 行（两个端点已存在），重启后自动出现在列表与 `llms.txt` 中。

4. 若技能需要新的权限，说明它实际调用的 API 需要先授权给对应角色；Skills 本身不扩权。

## 编写建议

- 面向「第一次接触这个系统的 Agent」写，把前置条件（令牌从哪来、通道怎么建）写在最前面。
- 每一步都给可执行的形态：具体方法、路径、参数、示例响应字段名。
- 明确失败语义。例如「返回 403 时检查用户安全操作权限与数据范围」比「需要权限」有用得多。
- 不要把凭据、内网地址、真实账号写进技能正文。

相关页面：[MCP Server](/keel/docs/mcp/)、[LLMs.txt](/keel/docs/llms-txt/)、[API 参考](/keel/docs/api/)。
