# 「AI 集成」模块实施计划（开源版）

> 目标：让 Keel 开源后对 AI Agent 友好——LLM 可自动发现项目（llms.txt）、可复用官方操作技能（Skills）、可通过 MCP 协议直接操作系统。管理端新增顶级菜单「AI 集成」承载三个页面。

## 一、总体架构

```
AI 消费方                    Keel
┌─────────────┐   GET /llms.txt        ┌──────────────────────────┐
│ Claude/ChatGPT│ ◀────(公开,免鉴权)────│ Gin: llms.txt 生成器      │
│ Cursor/Agent  │                       │ (基于路由+技能+文档自描述) │
└─────────────┘                        └──────────────────────────┘
┌─────────────┐   GET /api/v1/skills   ┌──────────────────────────┐
│ Agent Skills │ ◀────(Casbin 鉴权)──── │ audit 风格 skills 只读模块 │
└─────────────┘                        └──────────────────────────┘
┌─────────────┐   POST /mcp (Streamable│ ┌────────────────────────┐
│ Claude Desktop│ ────HTTP + Bearer)──▶ │ │ MCP Server (只读工具集) │
│ /任何 MCP 客户端│                      │ └────────────────────────┘
└─────────────┘                        └──────────────────────────┘
管理端「AI 集成」菜单 = 三个页面对上述能力做可视化（预览/浏览/接入指引）
```

## 二、后端设计

### 2.1 llms.txt 生成器（公开路由）

- 路由：`GET /llms.txt`，挂在公开组（免鉴权、跳过 payload 加密中间件），`Content-Type: text/plain; charset=utf-8`
- 生成器 `server/internal/modules/aiintegration/llmstxt.go`：从路由注册表 + skills 清单 + 静态元数据拼装，Markdown 格式：
  - `# Keel`、`> 简介`（开源中后台管理系统，Go + Umi Max，AI Agent 可操作）
  - 分区：`## 文档`（README/部署 notes/延迟基线链接）、`## 公开接口`（/health/ready、/llms.txt 自身）、`## 鉴权接口`（按模块分组的 /api/v1 端点清单 + Bearer/加密说明 + Skills/MCP 入口）
- Casbin：公开路由不注册 API 行
- 管理页 `LLMs.txt`：展示生成内容（等宽只读文本块）+ 一键复制 + 各 AI 消费方接入说明卡片（Claude Code `/init` 类比、ChatGPT「自定义 GPT」文档粘贴、Cursor Rules 引用）

### 2.2 Skills 只读模块

- 仓库新增 `skills/` 目录，首批 3 个 SKILL.md（frontmatter: name/description；正文为操作指引 Markdown）：
  - `user-management`：用 /api/v1/users 查询/查看/禁用用户（含登录、加密说明、分页参数示例）
  - `system-health`：/health/ready、/logs 巡检、依赖状态解读
  - `backup-ops`：备份恢复脚本与校验步骤（对齐现有备份恢复 job）
- 后端新模块 `server/internal/modules/aiintegration/`：
  - `GET /api/v1/skills` → `{items:[{name,description}]}`（扫 skills/ 目录 frontmatter）
  - `GET /api/v1/skills/{name}` → `{name,description,content}`（路径穿越防护：name 仅允许 `[a-z0-9-]`）
  - 两个端点走 RequireAuth + Casbin；种子新增 API 行 `skills_list`/`skills_get` 挂到新菜单
- 管理页 `Agent Skills`：卡片网格（name/description）→ 点击抽屉 Markdown 渲染详情（前端用轻量渲染，不引大依赖：`dangerouslySetInnerHTML` + 简易 md 转 HTML 或 `<pre>` 等宽展示——采用轻量 md-it 替代方案：自行渲染标题/代码块/列表的最小实现，避免新增依赖）

### 2.3 MCP Server（Streamable HTTP，只读工具集）

- 传输：`POST /mcp`（Streamable HTTP，单端点 JSON-RPC；免加密但强制 Bearer Token = 现有 Access Token，走 RequireAuth + Casbin）
- 新文件 `server/internal/modules/aiintegration/mcp.go`：最小 JSON-RPC 2.0 实现（无第三方 SDK）
  - `initialize` → 返回 serverInfo（name: keel-mcp，capabilities: tools）
  - `tools/list` → 只读工具集（映射现有 service）：
    - `list_users`（分页查用户：id/username/status）
    - `get_system_status`（health/ready + 依赖状态）
    - `query_logs`（/logs 同参数：type/username/result/start_at/end_at）
    - `list_skills`、`get_skill`
    - `get_dict_items`（按类型码查字典项）
  - `tools/call` → 分发到现有 service 只读方法；错误映射 JSON-RPC error
- 每工具的输入 `inputSchema`（JSON Schema）供客户端展示
- 管理页 `MCP Server`：连接信息代码块（URL=`{origin}/mcp`、Header `Authorization: Bearer <access_token>`、`Content-Type: application/json`、`Accept: application/json, text/event-stream`）、`tools/list` 响应 JSON 示例、Claude Desktop 接入步骤（mcp-remote 桥接示例）与 curl 验证命令

### 2.4 Casbin 种子

- 新菜单：`ai_integration` 目录（AI 集成，icon RobotOutlined，path /ai）+ 三个菜单 `ai_llms_txt`(/ai/llms-txt)、`ai_skills`(/ai/skills)、`ai_mcp`(/ai/mcp)
- 新 API 行：`skills_list`、`skills_get`（/mcp 走用户自有 token，不注册 API 行——与 /api/v1/auth 同理走鉴权中间件但不参与 Casbin 细粒度）
- 菜单-API 关联：两个 skills API 挂到 `ai_skills` 菜单
- 超管角色自动获得（现有 role_menus 种子机制）

## 三、前端设计

- 路由（routes.ts）：`/ai/llms-txt`、`/ai/skills`、`/ai/mcp` 三条 protectedRoute；菜单为后端下发（seed 同步新增），前端路由 path 与后端菜单 path 对齐（路由契约）
- 页面（`src/pages/ai/{llms-txt,skills,mcp}/index.tsx`）：
  - 三页统一顶部说明区（该能力的价值 + 一句话接入方式）
  - LLMs.txt：等宽文本块展示 `GET /llms.txt` 内容 + 复制按钮 + 三个消费方接入卡片
  - Skills：卡片网格 + 抽屉 Markdown 详情（轻量渲染器：标题/代码块/列表/粗体，~80 行）
  - MCP：连接信息（origin 动态取 window.location）+ 工具清单表（tools/list 静态展示）+ curl 验证示例
- 组件风格沿用 antd v6 + 现有卡片/代码块样式（对齐 AI 集成原型 docs/prototypes/*.html）

## 四、数据契约（JSON 示例）

```json
// GET /api/v1/skills
{"code":0,"data":{"items":[{"name":"user-management","description":"查询与管理后台用户"}]},"message":"ok"}
// GET /api/v1/skills/user-management
{"code":0,"data":{"name":"user-management","description":"查询与管理后台用户","content":"---\nname: user-management\n---\n# 用户管理技能\n..."},"message":"ok"}
// POST /mcp tools/list（Bearer 后）
{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"list_users","description":"分页查询用户","inputSchema":{"type":"object","properties":{"page":{"type":"integer"}}}}]}}
// POST /mcp tools/call
{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"总用户 42，启用 40"}]}}
```

## 五、实施顺序与验收

| 序 | 内容 | 验收 |
|---|---|---|
| 1 | skills/ 目录三个 SKILL.md + aiintegration 模块（skills 端点 + llms.txt 生成器 + MCP Server）+ 种子 | curl 免鉴权 /llms.txt 200；Bearer 后 /api/v1/skills、POST /mcp initialize/tools/list/tools/call 全通；无 token 401 |
| 2 | 前端三页 + 路由 + 种子菜单 | 浏览器三页可访问；LLMs.txt 预览内容与 curl 一致；Skills 抽屉渲染；MCP 页连接信息可复制 |
| 3 | e2e 增补（/llms.txt 200、/api/v1/skills 401/200）+ race 全量 + push | 全绿 |

## 六、风险

- MCP 只读工具仍可能泄露数据 → 默认 Casbin 拒绝无授权角色；文档建议为 AI 创建专用低权限角色
- Streamable HTTP 兼容性 → 同时支持 `Accept: application/json`（非 SSE 响应）单响应模式
- skills 目录路径穿越 → name 白名单校验
