---
title: LLMs.txt
description: /llms.txt 的生成机制、内容结构、路由元数据来源与 AI 消费方式
---

`GET /llms.txt` 是 Keel 对 LLM 的自描述索引：一个纯文本 Markdown 文件，告诉 AI Agent 这个系统是什么、有哪些接口、怎么认证、有哪些操作技能可用。它挂在公开路由组，免鉴权、跳过 payload 加密。

## 机制

生成器在 `server/internal/modules/aiintegration/llmstxt.go`，启动时注册：

```go
skills.RegisterLLMs(router, metadata, logger)
router.GET("/llms.txt", handler)   // 每次请求实时生成
```

三个输入源：

| 输入 | 来源 | 用途 |
| --- | --- | --- |
| 路由表 | `router.Routes()`（Gin 运行时注册的完整路由） | 决定列出哪些端点 |
| 分组元数据 | `sys_apis` 表中 `status = 'enabled' AND deleted_at IS NULL` 的行 | 决定每个端点的分组与中文标签 |
| 技能清单 | `skills/` 目录下各 `SKILL.md` 的 frontmatter | 追加操作技能章节 |

注意 `sys_apis` 只在**启动时读一次**（`registerLLMs` 里 `Find(&apis)`），之后在内存里建 `method + " " + path → RouteGroup` 的映射。运行时新增的 API 行要重启后才会出现在 `llms.txt` 里；而路由清单走 `router.Routes()`，是实时的。

响应头为 `Content-Type: text/plain; charset=utf-8`。该路由直接挂在 engine 上，不经过 `/api/v1` 组的 `Cache-Control: no-store` 设置，也不受 payload 加密层约束。

## 内容结构

输出固定为六段：

```text
# Keel

> 开源中后台管理系统，使用 Go、Gin 和 Umi Max，提供 API、Agent Skills 与 MCP 只读工具供 AI Agent 使用。

## 文档
- [项目仓库](...)
- [部署注意事项](...)
- [接口延迟基线](...)

## 公开接口
- [健康检查](/health/ready) — PostgreSQL 和 Redis 就绪状态
- [llms.txt](/llms.txt) — 项目自描述索引

## 鉴权接口
使用 POST /api/v1/auth/login 获取 Access Token。...
/api/v1 使用 payload v1。...

- [Agent Skills](/api/v1/skills) — 查询操作技能清单与正文
- [MCP Server](/mcp) — POST，Streamable HTTP 单 JSON 响应，Bearer 鉴权，...

## 核心接口（/api/v1）

### 用户管理
- GET /api/v1/users — 用户列表
...

## 操作技能（Skills）
- [user-management](/api/v1/skills/user-management) — 查询、查看与禁用后台用户，包含登录、请求加密与分页示例
```

### 第一段：标题与简介

固定文案，说明技术栈与三条 AI 通道（API、Skills、MCP）。

### 第二段：文档链接

指向仓库中的 `README`、`docs/deployment-notes.md`、`docs/latency-baseline.md`。链接基于仓库地址常量拼接，不随部署域名变化。

### 第三段：公开接口

`/health/ready` 与 `/llms.txt` 自身。这两条是 AI 冷启动时唯一能直接访问的端点，用于确认实例存活与获取索引。

### 第四段：鉴权接口

固定说明两件事：`POST /api/v1/auth/login` 换 Access Token、业务接口要 `Authorization: Bearer`；`/api/v1` 需要 payload v1，先 `POST /api/v1/auth/payload-key` 建通道。随后列出 Skills 与 MCP 两个 AI 入口。

### 第五段：核心接口（按分组）

从 `router.Routes()` 中筛选 `/api/v1/` 前缀、且**排除** `/api/v1/auth/` 的 GET/POST/PUT/DELETE 路由，按 `sys_apis.group_name` 归组后分组输出。分组名按字典序排序，组内条目也排序。

`/api/v1/auth/*` 被整体排除是有意的：认证流程已在上文用自然语言解释；而且该前缀下的路由既有免密的握手、OIDC 跳转，也有需 Bearer 的会话管理，混在分组里只会增加噪音。

未在 `sys_apis` 中登记的路由落到 `### 其他` 分组，只输出 `METHOD /path`，无中文标签。这也是发现「忘记登记 API 行」的一个侧面信号。

### 第六段：操作技能

遍历 `skills/` 目录，输出 `- [name](/api/v1/skills/name) — description`。`description` 中的换行与多余空白被压缩为单空格，便于 LLM 一行读完。

若技能目录读取失败，只记 warning 并继续（`load skills for llms.txt`），`llms.txt` 依然可用，只是缺少技能章节。

## AI 如何消费

典型的三步：

```bash
# 1) 拉取索引
curl -sS https://<your-host>/llms.txt

# 2) 建 payload v1 通道（拿到 key_id 与服务端公钥）
curl -sS -X POST https://<your-host>/api/v1/auth/payload-key \
  -H 'Content-Type: application/json' \
  -d '{"version":"v1","public_key":"<Base64URL P-256 公钥>"}'

# 3) 按索引读技能正文
curl -sS https://<your-host>/api/v1/skills/user-management \
  -H "Authorization: Bearer $TOKEN" -H "X-Payload: v1.<key_id>.<seq>.<tag>"
```

给不同客户端的建议：

- **Claude Code / Cursor / 其他编码代理**：把 `llms.txt` 作为项目上下文引入，或直接在提示里贴 URL，让它先读索引再决定调用哪些接口。
- **ChatGPT 自定义 GPT / 其他对话式助手**：把 `llms.txt` 全文粘进知识文件；由于 `/api/v1` 需要 payload 加密与令牌，通常只让助手做「读文档、给调用方案」，实际执行交给 MCP。
- **需要真实操作系统的 Agent**：优先走 [MCP Server](/keel/docs/mcp/)，它把加密与鉴权都封装在服务端；`llms.txt` 用于理解上下文。

## 手工检查

```bash
# 应返回 200 且带 # Keel 首行
curl -s -o /dev/null -w '%{http_code}\n' https://<your-host>/llms.txt

# 检查分组是否正确（未登记的路由会落到「其他」）
curl -s https://<your-host>/llms.txt | grep -A2 '^### '
```

常见问题：新增接口后 `llms.txt` 里没有它，或落到「其他」分组——检查 `sys_apis` 是否插入了对应 `method`/`path` 并设 `status='enabled'`，然后重启服务。

相关页面：[MCP Server](/keel/docs/mcp/)、[Agent Skills](/keel/docs/skills/)、[API 参考](/keel/docs/api/)。
