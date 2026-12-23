---
name: keel-oidc
description: 修改或排查 Keel 的OIDC 登录及第三方身份绑定时使用，定位 Callback 及关联测试。
---

# OIDC 登录及第三方身份绑定

从仓库根定位 `server/internal/platform/auth/oidc/oidc.go`，先查 `Callback`。只核实本次变更涉及的分支。

## 调用链与边界

从 auth/routes.go 对照 providers、login、callback 与 RequireAuth 下的 link。LoginURL 发起授权；回调与 identity.go 中 Link、Unlink 的责任不同。

## 修改要点

对照配置与 server/api/modules/oidc.yaml，保留 state、nonce 和回调目标校验。auth_identities 同时约束 provider+subject 和 user_id+provider；处理重复绑定、解绑及错误重定向。不要把提供商密钥传给浏览器。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/auth/...`。升级 `server/go.mod` 中的 go-jose 后，另在 server 运行 `go run golang.org/x/vuln/cmd/govulncheck@latest ./...`，核对 ID Token 校验链。确认 TestOIDCLoginStateNonceAndIdentity、TestX4OIDCUnlinkHTTP 执行而非跳过。

相关：[account](../keel-account/SKILL.md)、[auth](../keel-auth/SKILL.md)、[session](../keel-session/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
