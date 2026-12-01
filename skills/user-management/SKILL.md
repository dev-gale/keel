---
name: user-management
description: 查询、查看与禁用后台用户，包含登录、请求加密与分页示例。
---

# 用户管理

## 1. 建立加密通道并登录

1. 通过 HTTPS 向 `POST /api/v1/auth/payload-key` 提交 `version: v1` 与 P-256 临时公钥 `public_key`，使用 Base64URL 编码公钥。
2. 按 `docs/deployment-notes.md` 的 payload v1 约定，从 ECDH 共享密钥派生请求与响应密钥。可复用 `frontend/src/services/request.ts` 中的 `createPayloadTransport`。
3. 通过加密通道调用 `POST /api/v1/auth/login`，提交 `username`、`password`。启用验证码或 MFA 时完成服务端返回的验证流程，再读取 `data.access_token`。
4. 业务请求使用 `Authorization: Bearer <access_token>`。GET 请求也需要 `X-Payload` 证明，按原样绑定路径、查询字符串及 Authorization。登录凭据和令牌不要写入命令历史或日志。

## 2. 查询和查看用户

```http
GET /api/v1/users?page=1&page_size=20&status=enabled
GET /api/v1/users?page=2&page_size=20&keyword=demo
GET /api/v1/users/123
```

- 列表返回 `data.items`、`data.total`、`data.page` 与 `data.page_size`。`page` 从 1 开始，`page_size` 上限为 100。
- 根据目标用户的 ID 查询详情，核对用户名、当前状态及所属组织。接口先校验角色是否有 API 权限，再按 `all`、`self`、`org`、`org_children` 或 `custom_org` 限制可读写的用户；空范围不能访问用户。

## 3. 禁用用户

确认目标用户及变更授权后，调用 `PUT /api/v1/users/123/status`。将以下 JSON 按 payload v1 加密后提交。

```json
{"status":"disabled"}
```

成功后重新查询详情，检查 `data.status` 为 `disabled`。返回 403 时检查用户安全操作权限和数据范围。
