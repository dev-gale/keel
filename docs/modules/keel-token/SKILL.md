---
name: keel-token
description: 修改或排查 Keel 的不透明令牌与摘要契约时使用，定位 NewManager 及关联测试。
---

# 不透明令牌与摘要契约

从仓库根定位 `server/internal/platform/auth/token/token.go`，先查 `NewManager`。只核实本次变更涉及的分支。

## 调用链与边界

从 auth/kernel.go 进入 Manager。NewToken、Hash 和 CaptchaAnswer 有不同调用方，令牌的存储表示同时关联 Redis 访问缓存与 auth_refresh_tokens。

## 修改要点

保持客户端令牌不透明，勿改用 JWT 或在日志、URL、测试快照记录凭据。配置变更必须考虑多进程一致性、旧会话失效范围及恢复方案，禁止为调试随意更换应用密钥。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/auth/...`。核实 TestTokenHashIsStableAndSecretBound、令牌到期及双端刷新行为。

相关：[session](../keel-session/SKILL.md)、[captcha](../keel-captcha/SKILL.md)、[config](../keel-config/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
