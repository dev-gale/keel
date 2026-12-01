---
title: MCP Server
description: 内置 MCP Server 的协议版本、6 个只读工具签名、返回格式与客户端接入
---

Keel 内置一个 MCP（Model Context Protocol）Server，让 Claude Desktop 等 MCP 客户端直接查询用户、日志、字典与技能。单端点 `POST /mcp`，JSON-RPC 2.0 over Streamable HTTP，只读工具集，无第三方 SDK 依赖。

## 端点与传输

| 项 | 值 |
| --- | --- |
| 路径 | `POST /mcp` |
| 协议版本 | `2025-06-18`（兼容 `2025-03-26`） |
| 鉴权 | `Authorization: Bearer <access_token>`，复用普通登录令牌 |
| 请求体上限 | 64 KiB |
| 响应 | 单个 JSON 响应（非 SSE） |
| 方法 | 仅 POST；`GET /mcp` 返回 405 并带 `Allow: POST` |

`/mcp` 不在 `/api/v1` 下，因此**不走 payload 加密层**，body 是普通 JSON。鉴权走 `RequireAuth`，与 REST 接口共用 Access Token。

### 请求前置条件

1. `Content-Type: application/json`（严格匹配媒体类型，带 charset 之外的参数可以，但主类型必须是这个），否则 `415` + `-32600`。
2. 若要声明版本，带 `MCP-Protocol-Version` 头；该头可省略，但给了就必须是受支持版本，否则 `400` + `-32600` + `unsupported protocol version`。
3. `Origin` 头可省略；给了就必须是单值、且命中 `CORS_ALLOWED_ORIGINS`，否则 `403`（裸状态码）。
4. body 必须是合法 UTF-8 JSON 对象，含 `jsonrpc: "2.0"`、`method`、可选 `id`。

`id` 缺失代表通知（notification）：服务端返回 `202 Accepted` 且**不执行任何工具**。因此所有真实调用都必须带 `id`。`id` 只接受字符串、数字或负数，其他类型判为非法请求。

响应统一带 `Cache-Control: no-store`。

## 支持的方法

| `method` | 说明 |
| --- | --- |
| `initialize` | 返回 `protocolVersion`、`capabilities`、`serverInfo` |
| `ping` | 返回空对象 |
| `tools/list` | 返回全部工具定义（含 `inputSchema`） |
| `tools/call` | 执行工具 |

`initialize` 的响应：

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "protocolVersion": "2025-06-18",
    "capabilities": { "tools": {} },
    "serverInfo": { "name": "keel-mcp", "version": "1.0.0" }
  }
}
```

客户端 `initialize` 时传的 `protocolVersion` 若受支持则原样回显，否则一律回 `2025-06-18`（不做拒绝），这样老客户端能继续工作。

未识别的方法返回 `-32601` + `method not found`。

## 6 个工具

所有工具的 `annotations.readOnlyHint` 均为 `true`。`tools/list` 返回的每一项包含 `name`、`description`、`inputSchema`、`annotations`。

工具调用前会按「工具对应的 REST 权限」做 Casbin 校验，即 `Authorize(ctx, GET, <permission>)`；无权限返回 JSON-RPC `-32003`。`get_system_status` 不映射任何 REST 权限，登录即可调用。

| 工具 | 说明 | 对应权限 |
| --- | --- | --- |
| `list_users` | 分页查询用户 | `GET /api/v1/users` |
| `get_system_status` | 健康检查与依赖状态 | 无 |
| `query_logs` | 查询统一审计日志 | `GET /api/v1/logs` |
| `list_skills` | 列出官方操作技能 | `GET /api/v1/skills` |
| `get_skill` | 读取技能正文 | `GET /api/v1/skills/:name` |
| `get_dict_items` | 按类型码查询启用的字典项 | `GET /api/v1/dicts/:code` |

### list_users

参数（全部可选）：

| 参数 | 类型 | 约束 |
| --- | --- | --- |
| `page` | integer | `minimum: 1`，`default: 1` |
| `page_size` | integer | `minimum: 1`，`maximum: 100`，`default: 20` |
| `status` | string | 枚举 `enabled` / `disabled` |

返回 `PageData`：`items` 中每项只有 `id`、`username`、`status` 三个字段，另有 `total`、`page`、`page_size`。结果受调用者角色的数据范围（`data_scope`）约束，不是全表。

```json
{"items":[{"id":1,"username":"admin","status":"enabled"}],"total":1,"page":1,"page_size":20}
```

`page_size` 超 100 返回 `-32602` + `invalid page or page_size`；`status` 非枚举值返回 `-32602`。

### get_system_status

无参数（`inputSchema` 为空对象且 `additionalProperties: false`）。返回 `/health/ready` 的同一结构：

```json
{"status":"ok","postgres":true,"redis":true}
```

PostgreSQL 不通时为 `{"status":"unavailable","postgres":false}`，此时没有 `redis` 字段。Redis 不通时为 `{"status":"unavailable","postgres":true,"redis":false}`。

### query_logs

参数（全部可选）：

| 参数 | 类型 | 约束 |
| --- | --- | --- |
| `page` | integer | `minimum: 1`，默认 1 |
| `page_size` | integer | `1–100`，默认 20 |
| `type` | string | 枚举 `operation` / `login` / `request` |
| `username` | string | 精确匹配 |
| `result` | string | 结果过滤 |
| `start_at` | string | `format: date-time`，RFC3339 |
| `end_at` | string | `format: date-time`，RFC3339 |

时间跨度上限 90 天，`start_at` 不能晚于 `end_at`，否则 `-32602`。返回 `PageData`，`items` 为 `LogView` 结构（`type`、`username`、`module`、`action`、`request_id`、`method`、`route_path`、`status`、`latency_ms`、`result` 等）。

### list_skills

无参数。返回：

```json
{"items":[{"name":"backup-ops","description":"使用仓库的 PostgreSQL 备份、隔离恢复校验与恢复脚本。"}]}
```

### get_skill

参数：

| 参数 | 类型 | 约束 | 必填 |
| --- | --- | --- | --- |
| `name` | string | 正则 `^[a-z0-9-]+$` | 是 |

返回 `{"name":"...","description":"...","content":"<SKILL.md 全文>"}`。名称合规但不存在返回 `-32004` + `skill not found`；名称不合规返回 `-32602`。

### get_dict_items

参数：

| 参数 | 类型 | 约束 | 必填 |
| --- | --- | --- | --- |
| `type_code` | string | `minLength: 1`，`maxLength: 64` | 是 |

返回字典项数组（注意不是 `PageData`，直接是数组）：

```json
[{"label":"启用","value":"enabled","color":"green"}]
```

只返回启用状态的项，限当前租户。

## 返回格式

`tools/call` 的成功结果包装成 MCP 的 content 数组，`text` 字段是**序列化后的 JSON 字符串**：

```json
{
  "jsonrpc": "2.0",
  "id": 2,
  "result": {
    "content": [
      {
        "type": "text",
        "text": "{\"items\":[{\"id\":1,\"username\":\"admin\",\"status\":\"enabled\"}],\"total\":1,\"page\":1,\"page_size\":20}"
      }
    ]
  }
}
```

客户端需要再解析一次 `text`。

## JSON-RPC 错误码

| `code` | HTTP | 触发场景 |
| --- | --- | --- |
| `-32700` | 400 | body 非法 JSON 或非 UTF-8 |
| `-32600` | 400 / 415 | 非 JSON-RPC 2.0 请求、协议版本不支持、`Content-Type` 不正确 |
| `-32601` | 200 | 未知方法 |
| `-32602` | 200 | 参数非法（含工具参数校验失败、工具名缺失） |
| `-32603` | 200 | 内部错误 |
| `-32003` | 200 | 无权限（映射自 HTTP 403） |
| `-32004` | 200 | 资源不存在（映射自 HTTP 404） |

业务错误映射到 HTTP 状态后再转成 JSON-RPC 码：`apperror` 的 400 → `-32602`，403 → `-32003`，404 → `-32004`，其余 → `-32603`。除传输层错误（鉴权失败 401、体积超限、非法 JSON）外，应用层错误一律以 HTTP 200 返回错误对象。

工具参数解码是**严格模式**：出现未定义的字段会直接失败（`DisallowUnknownFields`）。客户端传入多余参数会拿到 `-32602` + `invalid tool arguments`。

## 客户端接入

### Claude Desktop

Claude Desktop 通过 `mcp-remote` 桥接远程 HTTP MCP Server。在 `claude_desktop_config.json` 中加入：

```json
{
  "mcpServers": {
    "keel": {
      "command": "npx",
      "args": [
        "mcp-remote",
        "https://<your-host>/mcp",
        "--header",
        "Authorization: Bearer ${KEEL_TOKEN}"
      ],
      "env": {
        "KEEL_TOKEN": "your-access-token-here"
      }
    }
  }
}
```

Access Token 有效期由 `auth.access_ttl` 决定（默认 15 分钟），过期后需要重新登录换新令牌并更新配置。给 AI 单独建低权限角色，不要用超级管理员令牌。

### curl 验证

```bash
TOKEN='your-access-token-here'

# 握手
curl -sS https://<your-host>/mcp \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}'

# 列工具
curl -sS https://<your-host>/mcp \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'

# 调用工具
curl -sS https://<your-host>/mcp \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_system_status","arguments":{}}}'
```

管理端的「AI 集成 → MCP Server」页面会按当前站点 origin 生成同样的连接信息与工具清单。

## 限制与注意事项

- **只读**。没有写工具；任何变更操作请走 REST API 并配合人类确认。
- **单实例内省**。工具直接调用内部 service，不经过 HTTP 层，因此不受 payload 加密影响，但受数据范围与 Casbin 约束。
- **令牌即边界**。MCP 的安全边界是 Access Token 所属用户与角色的权限；审计日志记录的是工具调用对应的 REST 路由。
- **无 SSE**。响应始终是单个 JSON 对象，客户端不能期望流式事件。

相关页面：[Agent Skills](/keel/docs/skills/)、[LLMs.txt](/keel/docs/llms-txt/)、[安全策略](/keel/docs/security/)。
